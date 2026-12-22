#!/usr/bin/perl
# MiraiBus API - JSON-Action-Dispatch fuer die Single-Page-App (index.cgi).
# Konventionen 1:1 von froniusmqtt/EaseeMQTT: eigenes applog(),
# url_param()-Routing, JSON::PP->utf8 durchgehend, run_capture() fuer jeden
# system()-Aufruf.
#
# Live-Werte und Diagnose gehen NICHT direkt auf den Bus, sondern an die
# lokale HTTP-Schnittstelle des laufenden Diensts (er ist der einzige
# Besitzer der seriellen Schnittstellen) - mit dem Token aus api.token.
use LoxBerry::System;
use LoxBerry::Web;
use CGI;
use JSON::PP;
use HTTP::Tiny;
use strict;
use warnings;

my $cgi = CGI->new;

sub run_capture {
    my (@cmd) = @_;
    my $capfile = "/tmp/miraibus_run_$$.out";
    open(my $oldout, '>&', \*STDOUT) or return (system(@cmd), '');
    open(my $olderr, '>&', \*STDERR) or return (system(@cmd), '');
    open(STDOUT, '>', $capfile) or return (system(@cmd), '');
    open(STDERR, '>&', \*STDOUT);
    my $rc = system(@cmd);
    open(STDOUT, '>&', $oldout);
    open(STDERR, '>&', $olderr);
    close $oldout; close $olderr;
    my $output = '';
    if (open(my $cf, '<', $capfile)) { local $/; $output = <$cf>; close $cf; }
    unlink $capfile;
    return ($rc, $output);
}

# Wie run_capture(), aber mit $stdin_text auf STDIN des Kindprozesses (fuer
# encrypt/decrypt - Passwort nie als Kommandozeilenargument).
sub run_capture_stdin {
    my ($cmd_ref, $stdin_text) = @_;
    my @cmd = @$cmd_ref;
    my $infile = "/tmp/miraibus_stdin_$$.tmp";
    open(my $ifh, '>', $infile) or return (1, '');
    chmod 0600, $infile;
    print $ifh $stdin_text;
    close $ifh;
    my $capfile = "/tmp/miraibus_run_$$.out";
    open(my $oldin, '<&', \*STDIN) or do { unlink $infile; return (system(@cmd), ''); };
    open(my $oldout, '>&', \*STDOUT) or do { unlink $infile; return (system(@cmd), ''); };
    open(my $olderr, '>&', \*STDERR) or do { unlink $infile; return (system(@cmd), ''); };
    open(STDIN, '<', $infile) or do { unlink $infile; return (system(@cmd), ''); };
    open(STDOUT, '>', $capfile) or do { unlink $infile; return (system(@cmd), ''); };
    open(STDERR, '>&', \*STDOUT);
    my $rc = system(@cmd);
    open(STDIN, '<&', $oldin);
    open(STDOUT, '>&', $oldout);
    open(STDERR, '>&', $olderr);
    close $oldin; close $oldout; close $olderr;
    my $output = '';
    if (open(my $cf, '<', $capfile)) { local $/; $output = <$cf>; close $cf; }
    unlink $capfile;
    unlink $infile;
    return ($rc, $output);
}

sub applog {
    my ($msg) = @_;
    my @t = localtime();
    my $ts = sprintf('%04d-%02d-%02d %02d:%02d:%02d', $t[5]+1900, $t[4]+1, $t[3], $t[2], $t[1], $t[0]);
    if (open(my $fh, '>>:encoding(UTF-8)', "$lbplogdir/api.log")) {
        print $fh "[$ts] $msg\n";
        close $fh;
    }
}

my $cfgfile       = "$lbpconfigdir/config.json";
my $tokenfile     = "$lbpconfigdir/api.token";
my $enginelogfile = "$lbplogdir/miraibus.log";
my $SERVICE       = 'miraibus.service';
my $BIN           = "$lbpbindir/miraibus";
my $LBHOME        = $ENV{LBHOMEDIR} || '/opt/loxberry';
# Uebergabedatei des Plattform-Plugins MiraiBase (optional, siehe README)
my $HARDWAREJSON  = "$LBHOME/config/plugins/miraibase/hardware.json";
my $DEVICE_TPLDIR = "$lbptemplatedir/devices";
# MQTT-TLS: in der Web-UI hochgeladenes Broker-/CA-Zertifikat (fester Name,
# kein frei waehlbarer Pfad - gleiches Konzept wie abfallio/MiraiBridge)
my $CAFILE        = "$lbpconfigdir/mqtt-ca.pem";

print $cgi->header(-type => 'application/json', -charset => 'utf-8', 'Cache-Control' => 'no-store');

sub out { print JSON::PP->new->utf8->canonical->encode($_[0]); exit 0; }
sub err { my ($msg) = @_; applog($msg); out({ ok => JSON::PP::false, error => $msg }); }

sub read_json_file {
    my ($file) = @_;
    return undef unless -f $file;
    local $/;
    open(my $fh, '<', $file) or return undef;
    my $text = <$fh>;
    close $fh;
    return eval { JSON::PP->new->utf8->decode($text) };
}

# -- LoxBerry-MQTT-Broker (general.json, gleicher Weg wie froniusmqtt) ------
sub mqtt_broker_conn {
    my $home = $ENV{LBHOMEDIR} || '/opt/loxberry';
    my $general = read_json_file("$home/config/system/general.json") || {};
    my $m = $general->{Mqtt} || {};
    return undef unless $m->{Brokerhost};
    return { host => $m->{Brokerhost}, port => $m->{Brokerport} || 1883,
             user => $m->{Brokeruser} || '', pass => $m->{Brokerpass} || '' };
}

# -- Passwort-Verschluesselung ueber den Dienst selbst (wie froniusmqtt) ----
sub encrypt_secret {
    my ($plain) = @_;
    return '' unless length($plain // '');
    my ($rc, $out) = run_capture_stdin([$BIN, 'encrypt', $cfgfile], $plain);
    err('Verschluesselung fehlgeschlagen - ist der Dienst korrekt installiert?') if $rc != 0;
    $out =~ s/\r?\n\z//;
    return $out;
}

# -- config.json -------------------------------------------------------------
my %CONFIG_DEFAULTS = (
    ports    => [],
    devices  => [],
    mqtt     => {
        use_local_broker => JSON::PP::true, host => '', port => 1883, username => '', password => '',
        topic_prefix => 'miraibus/', client_id => 'miraibus',
        tls => JSON::PP::false, tls_port => 8883, tls_ca_file => '', tls_servername => '',
    },
    api      => { listen => '127.0.0.1:8571' },
);

sub load_config {
    my %c = %CONFIG_DEFAULTS;
    my $data = read_json_file($cfgfile);
    if (ref($data) eq 'HASH') {
        for my $key (keys %$data) { $c{$key} = $data->{$key}; }
    }
    return \%c;
}

sub save_config {
    my ($body) = @_;
    my $existing = load_config();
    my %c = %$existing;
    $c{ports}    = ref($body->{ports}) eq 'ARRAY'   ? $body->{ports}   : [];
    $c{devices}  = ref($body->{devices}) eq 'ARRAY' ? $body->{devices} : [];
    $c{mqtt}     = { %{ $CONFIG_DEFAULTS{mqtt} }, %{ ref($body->{mqtt}) eq 'HASH' ? $body->{mqtt} : {} } };
    # api.listen wird nicht aus der Web-UI geaendert (nur von Hand in
    # config.json) - sonst koennte die UI sich selbst aussperren.
    $c{api}      = $existing->{api} || $CONFIG_DEFAULTS{api};

    if ($c{mqtt}{use_local_broker}) {
        my $broker = mqtt_broker_conn();
        if ($broker) {
            $c{mqtt}{host} = $broker->{host};
            $c{mqtt}{port} = $broker->{port} + 0;
            $c{mqtt}{username} = $broker->{user};
            $c{mqtt}{password} = encrypt_secret($broker->{pass});
        }
    } elsif (length($c{mqtt}{password} // '')) {
        $c{mqtt}{password} = encrypt_secret($c{mqtt}{password});
    } else {
        $c{mqtt}{password} = $existing->{mqtt}{password} // '';
    }
    $c{mqtt}{port} = ($c{mqtt}{port} // 1883) + 0;

    # TLS: opt-in. Der TLS-Port ist ein eigenes Feld, weil LoxBerrys
    # general.json nur den Klartext-Port kennt (bei "lokaler Broker" sonst
    # immer 1883 = Klartext-Listener).
    my $tls = $c{mqtt}{tls} && $c{mqtt}{tls} ne 'false' ? 1 : 0;
    $c{mqtt}{tls} = $tls ? JSON::PP::true : JSON::PP::false;
    my $tport = ($c{mqtt}{tls_port} // 8883);
    $tport = 8883 unless $tport =~ /^\d{1,5}$/ && $tport >= 1 && $tport <= 65535;
    $c{mqtt}{tls_port} = $tport + 0;
    $c{mqtt}{port} = $tport + 0 if $tls;
    my $sn = $c{mqtt}{tls_servername} // '';
    $sn =~ s/^\s+|\s+$//g;
    err('Ungueltiger Zertifikatsname (nur Buchstaben, Ziffern, Punkt und Bindestrich)')
        unless $sn eq '' || (length($sn) <= 253 && $sn =~ /^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$/);
    $c{mqtt}{tls_servername} = $sn;
    $c{mqtt}{tls_ca_file} = (-s $CAFILE) ? $CAFILE : '';
    delete $c{mqtt}{password_set};

    write_config(\%c);
    return \%c;
}

sub write_config {
    my ($c) = @_;
    my $tmp = "$cfgfile.tmp";
    open(my $fh, '>', $tmp) or err("Konnte config.json nicht schreiben: $!");
    print $fh JSON::PP->new->utf8->pretty->canonical->encode($c);
    close $fh;
    rename($tmp, $cfgfile) or err("Konnte config.json nicht ersetzen: $!");
}

sub run_json {
    my (@cmd) = @_;
    my ($rc, $o) = run_capture(@cmd);
    my $res = eval { JSON::PP->new->utf8->decode($o // '') };
    return ref($res) eq 'HASH' ? $res : undef;
}

sub validate_config {
    my ($rc, $out) = run_capture($BIN, 'validate', $cfgfile, $HARDWAREJSON);
    my $res = eval { JSON::PP->new->utf8->decode($out // '') };
    return $res if ref($res) eq 'HASH';
    return { ok => JSON::PP::false, error => 'Pruefung fehlgeschlagen: ' . ($out // ''), warnings => [] };
}

# -- Dienst ------------------------------------------------------------------
sub svc_status {
    my (undef, $active) = run_capture('systemctl', 'is-active', $SERVICE);
    chomp $active;
    my (undef, $pid) = run_capture('systemctl', 'show', '--property', 'MainPID', '--value', $SERVICE);
    chomp $pid;
    undef $pid if !$pid || $pid eq '0' || $active ne 'active';
    return { running => ($active eq 'active') ? JSON::PP::true : JSON::PP::false, pid => $pid, status => $active };
}

sub tail_log {
    my ($file, $n) = @_;
    return '' unless -f $file;
    open(my $fh, '<:encoding(UTF-8)', $file) or return '';
    my @lines = <$fh>;
    close $fh;
    my $start = @lines > $n ? @lines - $n : 0;
    return join('', @lines[$start .. $#lines]);
}

# -- Lokale API des Diensts --------------------------------------------------
sub daemon_call {
    my ($method, $path, $body) = @_;
    my $token = '';
    if (open(my $fh, '<', $tokenfile)) { $token = <$fh> // ''; close $fh; }
    $token =~ s/\s+//g;
    return { ok => JSON::PP::false, error => 'Dienst noch nicht gestartet (kein api.token) - siehe Seite "Status"' } unless $token;
    my $listen = load_config()->{api}{listen} || '127.0.0.1:8571';
    $listen =~ s/^0\.0\.0\.0:/127.0.0.1:/;
    my $http = HTTP::Tiny->new(timeout => 20);
    my %opt = (headers => { 'X-MiraiBus-Token' => $token, 'Content-Type' => 'application/json' });
    $opt{content} = JSON::PP->new->utf8->encode($body) if $body;
    my $res = $http->request($method, "http://$listen$path", \%opt);
    if ($res->{status} == 599) {
        return { ok => JSON::PP::false, error => 'Dienst nicht erreichbar - laeuft miraibus? (siehe Seite "Status")' };
    }
    my $data = eval { JSON::PP->new->utf8->decode($res->{content} // '') };
    return $data if ref($data) eq 'HASH';
    return { ok => JSON::PP::false, error => "Unerwartete Antwort des Diensts (HTTP $res->{status})" };
}

# -- Schnittstellen-Erkennung (ohne Root) + MiraiBase ----------------------
sub hw_status {
    my %r = (detected => {});
    my @tty;
    for my $pat ('/dev/ttySC*', '/dev/ttyAMA*', '/dev/ttyUSB*', '/dev/ttyACM*') {
        push @tty, map { { path => $_ } } glob($pat);
    }
    $r{detected}{tty} = \@tty;
    my @byid;
    for my $l (glob('/dev/serial/by-id/*')) {
        my $t = readlink($l) // '';
        $t =~ s{^(?:\.\./)+}{/dev/};
        push @byid, { path => $l, target => $t };
    }
    $r{detected}{by_id} = \@byid;
    # hardware.json von MiraiBase (fehlt sie: MiraiBase nicht installiert)
    $r{hardware} = read_json_file($HARDWAREJSON);
    $r{miraibase_url} = plugin_url('miraibase');
    return \%r;
}

# Web-Adresse eines anderen Plugins (/admin/plugins/<folder>/) aus LoxBerrys
# Plugin-Datenbank - der Ordner kann vom Namen abweichen (Kollisionsschutz).
sub plugin_url {
    my ($name) = @_;
    for my $f ("$LBHOME/data/system/plugindatabase.json", "$LBHOME/config/system/plugindatabase.json") {
        my $db = read_json_file($f);
        next unless ref($db) eq 'HASH' && ref($db->{plugins}) eq 'HASH';
        for my $p (values %{ $db->{plugins} }) {
            next unless ref($p) eq 'HASH' && ($p->{name} // '') eq $name;
            return "/admin/plugins/$p->{folder}/" if ($p->{folder} // '') =~ /^[A-Za-z0-9_-]+$/;
        }
        return undef;
    }
    return undef;
}

sub load_templates {
    my @t;
    for my $f (sort glob("$DEVICE_TPLDIR/*.json")) {
        my $d = read_json_file($f);
        push @t, $d if ref($d) eq 'HASH' && $d->{id};
    }
    return \@t;
}

# -- Dispatch ------------------------------------------------------------
my $action = $cgi->url_param('action') // '';
my $method = $ENV{REQUEST_METHOD} // 'GET';
applog("Request: action=$action method=$method") unless $action =~ /^(live|service_status|api_log|scan_status)$/;

sub redact_for_log {
    my ($data) = @_;
    if (ref($data) eq 'HASH') {
        my %out;
        for my $k (keys %$data) { $out{$k} = ($k =~ /pass|secret|token/i) ? '***' : redact_for_log($data->{$k}); }
        return \%out;
    }
    return [ map { redact_for_log($_) } @$data ] if ref($data) eq 'ARRAY';
    return $data;
}

sub read_json_body {
    my $raw = $cgi->param('POSTDATA');
    if (!defined($raw) || $raw eq '') { local $/; $raw = <STDIN>; }
    return {} unless $raw;
    my $data = eval { JSON::PP->new->utf8->decode($raw) };
    if (!$data) {
        applog("JSON-Parse-Fehler im Request-Body (" . length($raw) . " Bytes): $@");
        return {};
    }
    applog("Body: " . substr(JSON::PP->new->utf8->canonical->encode(redact_for_log($data)), 0, 2000));
    return ref($data) eq 'HASH' ? $data : {};
}

if ($action eq 'config') {
    if ($method eq 'POST') {
        my $body = read_json_body();
        save_config($body);
        my $v = validate_config();
        run_capture('sudo', 'systemctl', 'restart', $SERVICE);
        applog('Konfiguration gespeichert, Dienst neu gestartet' . (@{ $v->{warnings} || [] } ? ' (' . scalar(@{ $v->{warnings} }) . ' Warnung(en))' : ''));
        out({ ok => JSON::PP::true, warnings => $v->{warnings} || [], validate_error => $v->{error} });
    }
    my $cfg = load_config();
    my $broker = mqtt_broker_conn();
    $cfg->{local_broker_info} = $broker ? "$broker->{host}:$broker->{port}" : '';
    $cfg->{mqtt}{password_set} = length($cfg->{mqtt}{password} // '') ? JSON::PP::true : JSON::PP::false;
    $cfg->{mqtt}{password} = '';
    $cfg->{mqtt_ca_present} = (-s $CAFILE) ? JSON::PP::true : JSON::PP::false;
    out($cfg);
}
elsif ($action eq 'meta') {
    out({ templates => load_templates(), hw => hw_status() });
}
elsif ($action eq 'hw_status') {
    out(hw_status());
}
elsif ($action eq 'live') {
    out(daemon_call('GET', '/status'));
}
elsif ($action eq 'diag_read' || $action eq 'diag_write' || $action eq 'scan_start') {
    err('Nur per POST') unless $method eq 'POST';
    my $body = read_json_body();
    my %path = (diag_read => '/diag/read', diag_write => '/diag/write', scan_start => '/diag/scan');
    out(daemon_call('POST', $path{$action}, $body));
}
elsif ($action eq 'scan_status') {
    my $port = $cgi->url_param('port') // '';
    err('ungueltiger Port') unless $port =~ /^[a-z0-9][a-z0-9_-]{0,31}$/;
    out(daemon_call('GET', "/diag/scan?port=$port"));
}
elsif ($action eq 'service_status') {
    my $s = svc_status();
    $s->{log} = tail_log($enginelogfile, 150);
    out($s);
}
elsif ($action eq 'service_restart') {
    applog("Neustart von $SERVICE angefordert");
    my (undef, $o) = run_capture('sudo', 'systemctl', 'restart', $SERVICE);
    out({ ok => JSON::PP::true, output => $o });
}
# -- MQTT ueber TLS: Zertifikat hochladen/anzeigen/entfernen, Verbindungstest
elsif ($action eq 'mqtt_ca_upload') {
    err('Nur per POST') unless $method eq 'POST';
    my $up = $cgi->upload('ca');
    out({ success => JSON::PP::false, code => 'upload_failed' }) unless $up;
    my $data = '';
    binmode $up;
    read($up, $data, 65537);
    out({ success => JSON::PP::false, code => 'too_large' }) if length($data) > 65536;
    my $tmp = "/tmp/miraibus_ca_upload_$$";
    open(my $fh, '>:raw', $tmp) or out({ success => JSON::PP::false, code => 'upload_failed' });
    print $fh $data;
    close $fh;
    my $host = $cgi->param('host') // '';
    $host = '' unless $host =~ /^[A-Za-z0-9.:\[\]-]{1,253}$/;
    my $res = run_json($BIN, 'ca-import', $tmp, $CAFILE, $host);
    unlink $tmp;
    out({ success => JSON::PP::false, code => 'upload_failed' }) unless $res;
    if ($res->{success}) {
        my $c = load_config();
        $c->{mqtt}{tls_ca_file} = $CAFILE;
        write_config($c);
        applog("MQTT-TLS: Zertifikat gespeichert ($res->{info}{subject})");
    } else {
        applog("MQTT-TLS: Zertifikat abgelehnt ($res->{code})");
    }
    out($res);
}
elsif ($action eq 'mqtt_ca_info') {
    out({ path => '', info => undef }) unless -s $CAFILE;
    out(run_json($BIN, 'ca-info', $CAFILE) || { path => $CAFILE, info => undef });
}
elsif ($action eq 'mqtt_ca_remove') {
    err('Nur per POST') unless $method eq 'POST';
    unlink $CAFILE if -f $CAFILE;
    my $c = load_config();
    $c->{mqtt}{tls_ca_file} = '';
    write_config($c);
    applog('MQTT-TLS: Zertifikat entfernt');
    out({ success => JSON::PP::true });
}
elsif ($action eq 'mqtt_test') {
    out(run_json($BIN, 'mqtt-test', $cfgfile) || { ok => JSON::PP::false, kind => 'other', message => 'Keine Antwort vom Verbindungstest' });
}
elsif ($action eq 'api_log') {
    out({ log => tail_log("$lbplogdir/api.log", 150) });
}
else {
    err('Unbekannte Aktion');
}

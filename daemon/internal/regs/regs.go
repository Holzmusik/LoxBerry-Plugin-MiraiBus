// Package regs uebersetzt zwischen Modbus-Rohdaten und Werten: Datentypen,
// Wortreihenfolge, Skalierung, Formatierung, und plant, welche Register in
// einer gemeinsamen Anfrage gelesen werden (Plan). Bewusst ohne Abhaengigkeit
// zur Modbus-Bibliothek, damit alles per Unit-Test pruefbar ist.
package regs

import (
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
)

type Table string

const (
	Holding  Table = "holding"  // FC03 lesen, FC06/FC16 schreiben
	Input    Table = "input"    // FC04, nur lesen
	Coil     Table = "coil"     // FC01 lesen, FC05/FC15 schreiben
	Discrete Table = "discrete" // FC02, nur lesen
)

func (t Table) IsBit() bool { return t == Coil || t == Discrete }

func ParseTable(s string) (Table, error) {
	switch Table(s) {
	case Holding, Input, Coil, Discrete:
		return Table(s), nil
	case "":
		return Holding, nil
	}
	return "", fmt.Errorf("Registertyp %q unbekannt (holding, input, coil, discrete)", s)
}

var typeWords = map[string]int{
	"uint16": 1, "int16": 1,
	"uint32": 2, "int32": 2, "float32": 2,
	"uint64": 4, "int64": 4, "float64": 4,
	"bool": 1,
}

// Words: Anzahl 16-Bit-Register (bei bool: Anzahl Bits) eines Datentyps.
func Words(typ string) (int, error) {
	n, ok := typeWords[typ]
	if !ok {
		return 0, fmt.Errorf("Datentyp %q unbekannt", typ)
	}
	return n, nil
}

func ValidType(t Table, typ string) error {
	if _, err := Words(typ); err != nil {
		return err
	}
	if t.IsBit() != (typ == "bool") {
		if t.IsBit() {
			return fmt.Errorf("%s-Register haben immer den Datentyp bool", t)
		}
		return fmt.Errorf("Datentyp bool nur bei coil/discrete")
	}
	return nil
}

// Wortreihenfolge in der ueblichen Buchstaben-Notation, bezogen auf einen
// 32-Bit-Wert mit den Bytes A (hoechstwertig) .. D:
//
//	abcd  Big-Endian, hoechstwertiges Wort zuerst (Modbus-Standard)
//	cdab  niederwertiges Wort zuerst ("word swap", haeufig bei Zaehlern)
//	badc  Bytes in jedem Wort getauscht
//	dcba  komplett Little-Endian
//
// Bei 64-Bit-Werten gilt dasselbe Prinzip fuer alle vier Woerter.
func ValidOrder(o string) bool {
	switch o {
	case "abcd", "cdab", "badc", "dcba":
		return true
	}
	return false
}

// reorder bringt Rohbytes (so wie sie auf dem Bus kommen) in Big-Endian-
// Reihenfolge - und umgekehrt: jede der vier Varianten ist ihre eigene
// Umkehrung, deshalb dient dieselbe Funktion auch beim Schreiben.
func reorder(raw []byte, order string) []byte {
	b := append([]byte(nil), raw...)
	n := len(b) / 2
	switch order {
	case "cdab":
		for i := 0; i < n/2; i++ {
			j := n - 1 - i
			b[2*i], b[2*j] = b[2*j], b[2*i]
			b[2*i+1], b[2*j+1] = b[2*j+1], b[2*i+1]
		}
	case "badc":
		for i := 0; i < n; i++ {
			b[2*i], b[2*i+1] = b[2*i+1], b[2*i]
		}
	case "dcba":
		for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
			b[i], b[j] = b[j], b[i]
		}
	}
	return b
}

// DecodeRaw dekodiert die Rohbytes eines Registerwerts (2 Bytes pro Register,
// so wie sie auf dem Bus kommen).
func DecodeRaw(raw []byte, typ, order string) (float64, error) {
	n, err := Words(typ)
	if err != nil {
		return 0, err
	}
	if typ == "bool" {
		return 0, fmt.Errorf("bool ist kein Registertyp")
	}
	if len(raw) != 2*n {
		return 0, fmt.Errorf("%s braucht %d Bytes, %d erhalten", typ, 2*n, len(raw))
	}
	b := reorder(raw, order)
	var v float64
	switch typ {
	case "uint16":
		v = float64(binary.BigEndian.Uint16(b))
	case "int16":
		v = float64(int16(binary.BigEndian.Uint16(b)))
	case "uint32":
		v = float64(binary.BigEndian.Uint32(b))
	case "int32":
		v = float64(int32(binary.BigEndian.Uint32(b)))
	case "float32":
		v = float64(math.Float32frombits(binary.BigEndian.Uint32(b)))
	case "uint64":
		v = float64(binary.BigEndian.Uint64(b))
	case "int64":
		v = float64(int64(binary.BigEndian.Uint64(b)))
	case "float64":
		v = math.Float64frombits(binary.BigEndian.Uint64(b))
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("Geraet liefert keinen gueltigen Zahlenwert (NaN/Inf)")
	}
	return v, nil
}

// EncodeWords ist die Umkehrung von DecodeRaw fuer Schreibzugriffe: liefert
// die Registerwerte in Bus-Reihenfolge. Ganzzahltypen werden gerundet und
// auf ihren Wertebereich geprueft.
func EncodeWords(v float64, typ, order string) ([]uint16, error) {
	n, err := Words(typ)
	if err != nil {
		return nil, err
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil, fmt.Errorf("ungueltiger Wert")
	}
	b := make([]byte, 2*n)
	r := math.Round(v)
	inRange := func(lo, hi float64) error {
		if r < lo || r > hi {
			return fmt.Errorf("Wert %v ausserhalb des Bereichs von %s", v, typ)
		}
		return nil
	}
	switch typ {
	case "uint16":
		if err := inRange(0, math.MaxUint16); err != nil {
			return nil, err
		}
		binary.BigEndian.PutUint16(b, uint16(r))
	case "int16":
		if err := inRange(math.MinInt16, math.MaxInt16); err != nil {
			return nil, err
		}
		binary.BigEndian.PutUint16(b, uint16(int16(r)))
	case "uint32":
		if err := inRange(0, math.MaxUint32); err != nil {
			return nil, err
		}
		binary.BigEndian.PutUint32(b, uint32(r))
	case "int32":
		if err := inRange(math.MinInt32, math.MaxInt32); err != nil {
			return nil, err
		}
		binary.BigEndian.PutUint32(b, uint32(int32(r)))
	case "float32":
		binary.BigEndian.PutUint32(b, math.Float32bits(float32(v)))
	case "uint64":
		if err := inRange(0, 1<<53); err != nil {
			return nil, err
		}
		binary.BigEndian.PutUint64(b, uint64(r))
	case "int64":
		if err := inRange(-(1 << 53), 1<<53); err != nil {
			return nil, err
		}
		binary.BigEndian.PutUint64(b, uint64(int64(r)))
	case "float64":
		binary.BigEndian.PutUint64(b, math.Float64bits(v))
	default:
		return nil, fmt.Errorf("Datentyp %q nicht schreibbar", typ)
	}
	b = reorder(b, order)
	out := make([]uint16, n)
	for i := range out {
		out[i] = binary.BigEndian.Uint16(b[2*i:])
	}
	return out, nil
}

// Apply rechnet einen Rohwert in den Anzeigewert um: raw*scale + offset.
func Apply(raw, scale, offset float64) float64 {
	if scale == 0 {
		scale = 1
	}
	return raw*scale + offset
}

// Unapply ist die Umkehrung von Apply (fuer Schreibzugriffe).
func Unapply(v, scale, offset float64) float64 {
	if scale == 0 {
		scale = 1
	}
	return (v - offset) / scale
}

// Format liefert die Text-Darstellung fuer MQTT: Punkt als Dezimaltrenner,
// keine Exponentialschreibweise (Loxone kann damit nichts anfangen). Ohne
// feste Nachkommastellen werden Rundungsartefakte entfernt - float32 hat nur
// ~7 signifikante Stellen (230.1 statt 230.10000610351562), skalierte
// Ganzzahlen ~12 (23.4 statt 23.400000000000002). Ganze Zahlen bleiben exakt.
func Format(v float64, typ string, decimals *int) string {
	var s string
	switch {
	case decimals != nil && *decimals >= 0:
		s = strconv.FormatFloat(v, 'f', *decimals, 64)
	case v == math.Trunc(v) && math.Abs(v) < 1e15 && typ != "float32":
		s = strconv.FormatFloat(v, 'f', 0, 64)
	default:
		prec := 12
		if typ == "float32" {
			prec = 7
		}
		r, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'g', prec, 64), 64)
		s = strconv.FormatFloat(r, 'f', -1, 64)
	}
	if s == "-0" || (len(s) > 2 && s[:2] == "-0" && isAllZero(s[1:])) {
		s = s[1:]
	}
	return s
}

func isAllZero(s string) bool {
	for _, c := range s {
		if c != '0' && c != '.' {
			return false
		}
	}
	return true
}

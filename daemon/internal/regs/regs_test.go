package regs

import (
	"math"
	"testing"
)

func TestDecodeOrders(t *testing.T) {
	// 230.1 als float32 = 0x43661999
	cases := []struct {
		raw   []byte
		order string
	}{
		{[]byte{0x43, 0x66, 0x19, 0x99}, "abcd"},
		{[]byte{0x19, 0x99, 0x43, 0x66}, "cdab"},
		{[]byte{0x66, 0x43, 0x99, 0x19}, "badc"},
		{[]byte{0x99, 0x19, 0x66, 0x43}, "dcba"},
	}
	for _, c := range cases {
		v, err := DecodeRaw(c.raw, "float32", c.order)
		if err != nil {
			t.Fatalf("%s: %v", c.order, err)
		}
		if got := Format(v, "float32", nil); got != "230.1" {
			t.Errorf("%s: got %s, want 230.1", c.order, got)
		}
	}
}

func TestDecodeInts(t *testing.T) {
	v, _ := DecodeRaw([]byte{0xFF, 0xFE}, "int16", "abcd")
	if v != -2 {
		t.Errorf("int16: %v", v)
	}
	v, _ = DecodeRaw([]byte{0xFF, 0xFE}, "uint16", "abcd")
	if v != 65534 {
		t.Errorf("uint16: %v", v)
	}
	// 100000 = 0x000186A0, low word first
	v, _ = DecodeRaw([]byte{0x86, 0xA0, 0x00, 0x01}, "uint32", "cdab")
	if v != 100000 {
		t.Errorf("uint32 cdab: %v", v)
	}
	v, _ = DecodeRaw([]byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF}, "int64", "abcd")
	if v != -1 {
		t.Errorf("int64: %v", v)
	}
	// Energiezaehler-Stand muss exakt bleiben (keine Rundung auf 12 Stellen)
	v, _ = DecodeRaw([]byte{0x00, 0x00, 0x70, 0x48, 0x86, 0x0D, 0xDF, 0x79}, "uint64", "abcd")
	if got := Format(v, "uint64", nil); got != "123456789012345" {
		t.Errorf("uint64: %s", got)
	}
}

func TestDecodeNaN(t *testing.T) {
	if _, err := DecodeRaw([]byte{0x7F, 0xC0, 0x00, 0x00}, "float32", "abcd"); err == nil {
		t.Error("NaN muss als Fehler gemeldet werden")
	}
}

func TestDecodeLength(t *testing.T) {
	if _, err := DecodeRaw([]byte{0x00, 0x01}, "uint32", "abcd"); err == nil {
		t.Error("zu kurze Rohdaten muessen ein Fehler sein")
	}
}

func TestEncodeRoundTrip(t *testing.T) {
	for _, typ := range []string{"uint16", "int16", "uint32", "int32", "float32", "uint64", "int64", "float64"} {
		for _, order := range []string{"abcd", "cdab", "badc", "dcba"} {
			val := 1234.0
			if typ == "int16" || typ == "int32" || typ == "int64" {
				val = -1234
			}
			words, err := EncodeWords(val, typ, order)
			if err != nil {
				t.Fatalf("%s/%s: %v", typ, order, err)
			}
			raw := make([]byte, 2*len(words))
			for i, w := range words {
				raw[2*i], raw[2*i+1] = byte(w>>8), byte(w)
			}
			got, err := DecodeRaw(raw, typ, order)
			if err != nil || got != val {
				t.Errorf("%s/%s: got %v (%v), want %v", typ, order, got, err, val)
			}
		}
	}
}

func TestEncodeRange(t *testing.T) {
	if _, err := EncodeWords(70000, "uint16", "abcd"); err == nil {
		t.Error("70000 passt nicht in uint16")
	}
	if _, err := EncodeWords(-1, "uint32", "abcd"); err == nil {
		t.Error("-1 passt nicht in uint32")
	}
	if _, err := EncodeWords(math.NaN(), "float32", "abcd"); err == nil {
		t.Error("NaN darf nicht geschrieben werden")
	}
}

func TestScaleFormat(t *testing.T) {
	if got := Format(Apply(234, 0.1, 0), "uint16", nil); got != "23.4" {
		t.Errorf("Skalierung: %s", got)
	}
	if got := Unapply(23.4, 0.1, 0); math.Abs(got-234) > 1e-9 {
		t.Errorf("Unapply: %v", got)
	}
	two := 2
	if got := Format(1.005, "float32", &two); got != "1.00" && got != "1.01" {
		t.Errorf("decimals: %s", got)
	}
	if got := Format(-0.0001, "float32", &two); got != "0.00" {
		t.Errorf("-0 nicht entfernt: %s", got)
	}
	if got := Format(12345678, "float32", nil); got != "12345680" {
		t.Errorf("float32 gross: %s", got)
	}
	if got := Format(1e-9, "float64", nil); got != "0.000000001" {
		t.Errorf("keine Exponentialschreibweise erwartet: %s", got)
	}
}

func TestValidType(t *testing.T) {
	if ValidType(Coil, "uint16") == nil {
		t.Error("coil mit uint16 muss abgelehnt werden")
	}
	if ValidType(Holding, "bool") == nil {
		t.Error("holding mit bool muss abgelehnt werden")
	}
	if ValidType(Input, "float32") != nil {
		t.Error("input float32 ist gueltig")
	}
}

func TestPlanMerge(t *testing.T) {
	specs := []Spec{
		{Input, 0x0000, 2}, {Input, 0x0002, 2}, {Input, 0x0006, 2}, // Luecke 2
		{Input, 0x0034, 2},   // weit weg
		{Holding, 0x0000, 1}, // andere Tabelle
	}
	blocks := Plan(specs, 4, 0)
	if len(blocks) != 3 {
		t.Fatalf("erwartet 3 Bloecke, %d: %+v", len(blocks), blocks)
	}
	// Sortierung: holding < input
	if blocks[0].Table != Holding || blocks[1].Start != 0 || blocks[1].Count != 8 || blocks[2].Start != 0x34 {
		t.Errorf("unerwartete Bloecke: %+v", blocks)
	}
	if blocks[1].Items[2].Offset != 6 {
		t.Errorf("Offset falsch: %+v", blocks[1].Items)
	}
}

func TestPlanNoGap(t *testing.T) {
	blocks := Plan([]Spec{{Holding, 10, 1}, {Holding, 12, 1}}, 0, 0)
	if len(blocks) != 2 {
		t.Errorf("maxGap 0 darf keine Luecke ueberbruecken: %+v", blocks)
	}
	blocks = Plan([]Spec{{Holding, 10, 1}, {Holding, 11, 1}}, 0, 0)
	if len(blocks) != 1 || blocks[0].Count != 2 {
		t.Errorf("angrenzende Register gehoeren zusammen: %+v", blocks)
	}
}

func TestPlanMaxBlock(t *testing.T) {
	var specs []Spec
	for a := 0; a < 100; a += 2 {
		specs = append(specs, Spec{Input, a, 2})
	}
	blocks := Plan(specs, 0, 40)
	for _, b := range blocks {
		if b.Count > 40 {
			t.Errorf("Block zu gross: %d", b.Count)
		}
	}
	if len(blocks) != 3 {
		t.Errorf("erwartet 3 Bloecke (40+40+20), %d", len(blocks))
	}
}

func TestPlanOverlap(t *testing.T) {
	// gleiche Adresse einmal als uint32, einmal das High-Word als uint16
	blocks := Plan([]Spec{{Holding, 0, 2}, {Holding, 0, 1}}, 0, 0)
	if len(blocks) != 1 || blocks[0].Count != 2 || len(blocks[0].Items) != 2 {
		t.Errorf("Ueberlappung: %+v", blocks)
	}
}

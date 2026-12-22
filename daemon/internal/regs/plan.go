package regs

import "sort"

// Spec beschreibt, wo ein Wert liegt (fuer die Planung).
type Spec struct {
	Table   Table
	Address int
	Words   int // Register (bzw. Bits bei coil/discrete)
}

// Item ordnet einen Wert (Index in der Spec-Liste) seiner Position im Block zu.
type Item struct {
	Index  int
	Offset int // in Registern bzw. Bits ab Block.Start
}

// Block ist genau eine Modbus-Leseanfrage.
type Block struct {
	Table Table
	Start int
	Count int
	Items []Item
}

// Protokollgrenzen pro Anfrage (Modbus Application Protocol V1.1b3).
const (
	maxRegistersPerRead = 125
	maxBitsPerRead      = 2000
)

// Plan fasst nahe beieinanderliegende Werte derselben Tabelle zu moeglichst
// wenigen Anfragen zusammen. maxGap: wie viele unbenutzte Register zwischen
// zwei Werten mitgelesen werden duerfen (0 = nur direkt angrenzende - sicher
// fuer Geraete, die beim Lesen undefinierter Adressen mit "illegal data
// address" antworten). maxBlock: Obergrenze pro Anfrage (0 = Protokollgrenze);
// viele Zaehler erlauben weniger als die 125 Register des Standards.
func Plan(specs []Spec, maxGap, maxBlock int) []Block {
	if maxGap < 0 {
		maxGap = 0
	}
	idx := make([]int, len(specs))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool {
		sa, sb := specs[idx[a]], specs[idx[b]]
		if sa.Table != sb.Table {
			return sa.Table < sb.Table
		}
		return sa.Address < sb.Address
	})

	limit := func(t Table) int {
		l := maxRegistersPerRead
		if t.IsBit() {
			l = maxBitsPerRead
		}
		if maxBlock > 0 && maxBlock < l {
			l = maxBlock
		}
		return l
	}

	var blocks []Block
	var cur *Block
	curEnd := 0
	for _, i := range idx {
		s := specs[i]
		words := s.Words
		if words < 1 {
			words = 1
		}
		end := s.Address + words - 1
		newEnd := curEnd
		if end > newEnd {
			newEnd = end
		}
		if cur != nil && cur.Table == s.Table && s.Address <= curEnd+1+maxGap && newEnd-cur.Start+1 <= limit(s.Table) {
			curEnd = newEnd
		} else {
			if cur != nil {
				blocks = append(blocks, *cur)
			}
			cur = &Block{Table: s.Table, Start: s.Address}
			curEnd = end
		}
		cur.Items = append(cur.Items, Item{Index: i, Offset: s.Address - cur.Start})
		cur.Count = curEnd - cur.Start + 1
	}
	if cur != nil {
		blocks = append(blocks, *cur)
	}
	return blocks
}

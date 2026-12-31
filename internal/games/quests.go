package games

import (
	"encoding/hex"
	"fmt"
)

type Challenge struct {
	Kind, Title, Task, Clue, Hint, Answer string
}

// Puzzle builds a fictional puzzle from a 24-digit lowercase hex seed and a
// one-based level. All the information needed to solve it fits on two cards.
func Puzzle(seed, theme string, level int) Challenge {
	raw, err := hex.DecodeString(seed)
	if err != nil || len(raw) != 12 || level < 1 {
		return Challenge{}
	}
	venue := map[string]string{
		"cloud":    "Sky Dock",
		"database": "Index Hall",
		"admin":    "Council Room",
		"api":      "Relay Station",
	}[theme]
	if venue == "" {
		venue = "Puzzle Hall"
	}
	card := func(kind, title, task, clue, hint, answer string) Challenge {
		return Challenge{kind, venue + ": " + title, task, clue, hint, answer}
	}

	// Distinct prefixes keep the choices unambiguous even for an all-zero seed.
	var tags [3]string
	for i := range tags {
		tags[i] = fmt.Sprintf("%c%s-%d", 'a'+i, seed[8*i:8*i+8], level)
	}
	pick := int(raw[11] % 3)
	next, last := (pick+1)%3, (pick+2)%3
	switch (level - 1) % 7 {
	case 0:
		marks := [3]string{"moon", "kite", "bell"}
		return card("key_hunt", "Lost and Found",
			"Return the full key tag hanging under the "+marks[pick]+" symbol.",
			fmt.Sprintf("moon: %s | kite: %s | bell: %s", tags[0], tags[1], tags[2]),
			"Copy only the tag after the matching symbol.", tags[pick])
	case 1:
		// Restrict the alphabet so a small printed lookup table is sufficient.
		word := make([]byte, 8)
		for i := range word {
			word[i] = 'a' + raw[i]%6
		}
		answer := fmt.Sprintf("%s-%d", word, level)
		for i, j := 0, len(word)-1; i < j; i, j = i+1, j-1 {
			word[i], word[j] = word[j], word[i]
		}
		return card("decode_chain", "Mirror Tape",
			fmt.Sprintf("Decode each hex pair, reverse the resulting letters, then append -%d.", level),
			fmt.Sprintf("Tape: % x | 61=a 62=b 63=c 64=d 65=e 66=f", word),
			"Read the pairs from right to left using the printed table.", answer)
	case 2:
		a, b := raw[2], raw[7]
		return card("logic_gate", "Split Signal",
			"Compare the two rows column by column. Write 1 where the bits differ and 0 where they match. Append the printed suffix.",
			fmt.Sprintf("Top: %08b | Bottom: %08b | Suffix: -%s-%d", a, b, seed[16:], level),
			"Keep all eight bits, including leading zeros.", fmt.Sprintf("%08b-%s-%d", a^b, seed[16:], level))
	case 3:
		return card("privilege_ladder", "Badge Desk",
			"Choose the lowest badge that allows both reading and marking. Return its tag.",
			fmt.Sprintf("Low to high: %s reads; %s adds marking; %s adds stamping. Each badge keeps all lower abilities.", tags[last], tags[pick], tags[next]),
			"Stop as soon as both abilities are available.", tags[pick])
	case 4:
		return card("endpoint_chain", "Parcel Route",
			"Start at the starred stop. Follow exactly two arrows on the printed route and return the destination tag.",
			fmt.Sprintf("Start (*): %s | %s -> %s | %s -> %s | %s -> %s", tags[next], tags[0], tags[1], tags[1], tags[2], tags[2], tags[0]),
			"Use the first destination as the source for the second hop.", tags[pick])
	case 5:
		return card("time_gate", "Drying Ink",
			"Wait at least two seconds after opening the clue, then submit the receipt tag.",
			fmt.Sprintf("Batch: %s | Receipt: %s", tags[last], tags[pick]),
			"Copy the receipt, including its hyphen.", tags[pick])
	default:
		votes := [3]string{tags[pick], tags[pick], tags[pick]}
		votes[raw[0]%3] = tags[next]
		return card("social_proof", "Witness Booth",
			"Three witnesses recorded a parcel tag. Submit the tag reported by two of them.",
			fmt.Sprintf("Pilot: %s | Scout: %s | Clerk: %s", votes[0], votes[1], votes[2]),
			"Look for the exact repeat.", tags[pick])
	}
}

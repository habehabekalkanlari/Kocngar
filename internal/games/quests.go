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
		"cloud":    "Gök Rıhtımı",
		"database": "Dizin Salonu",
		"admin":    "Konsey Odası",
		"api":      "Röle İstasyonu",
	}[theme]
	if venue == "" {
		venue = "Bulmaca Salonu"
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
		marks := [3]string{"ay", "uçurtma", "çan"}
		return card("key_hunt", "Kayıp ve Bulundu",
			"Askıdaki tam anahtar etiketini "+marks[pick]+" sembolünün altından getirin.",
			fmt.Sprintf("ay: %s | uçurtma: %s | çan: %s", tags[0], tags[1], tags[2]),
			"İpucu: Yalnızca eşleşen sembolden sonraki etiketi kopyalayın.", tags[pick])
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
		return card("decode_chain", "Ayna Şeridi",
			fmt.Sprintf("Her onaltılık çifti çözün, oluşan harfleri ters çevirin, ardından -%d ekleyin.", level),
			fmt.Sprintf("Şerit: % x | 61=a 62=b 63=c 64=d 65=e 66=f", word),
			"Basılı tabloyu kullanarak çiftleri sağdan sola okuyun.", answer)
	case 2:
		a, b := raw[2], raw[7]
		return card("logic_gate", "Bölünmüş Sinyal",
			"İki satırı sütun sütun karşılaştırın. Bitler farklıysa 1, aynıysa 0 yazın. Basılı son eki ekleyin.",
			fmt.Sprintf("Üst: %08b | Alt: %08b | Son ek: -%s-%d", a, b, seed[16:], level),
			"Baştaki sıfırlar dahil sekiz bitin tamamını koruyun.", fmt.Sprintf("%08b-%s-%d", a^b, seed[16:], level))
	case 3:
		return card("privilege_ladder", "Rozet Masası",
			"Hem okumaya hem işaretlemeye izin veren en düşük rozeti seçin. Etiketini getirin.",
			fmt.Sprintf("Az yetkiden çoğa: %s okur; %s işaretleme ekler; %s damgalama ekler. Her rozet alt yetenekleri korur.", tags[last], tags[pick], tags[next]),
			"Her iki yetenek de kullanılabilir olur olmaz durun.", tags[pick])
	case 4:
		return card("endpoint_chain", "Koli Güzergâhı",
			"Yıldızlı durakta başlayın. Basılı güzergâhta tam olarak iki oku izleyin ve varış etiketini getirin.",
			fmt.Sprintf("Başlangıç (*): %s | %s -> %s | %s -> %s | %s -> %s", tags[next], tags[0], tags[1], tags[1], tags[2], tags[2], tags[0]),
			"İlk hedefi ikinci adımın kaynağı olarak kullanın.", tags[pick])
	case 5:
		return card("time_gate", "Kuruyan Mürekkep",
			"İpucunu açtıktan sonra en az iki saniye bekleyin, ardından makbuz etiketini gönderin.",
			fmt.Sprintf("Toplu iş: %s | Makbuz: %s", tags[last], tags[pick]),
			"Makbuzu tire işaretiyle birlikte kopyalayın.", tags[pick])
	default:
		votes := [3]string{tags[pick], tags[pick], tags[pick]}
		votes[raw[0]%3] = tags[next]
		return card("social_proof", "Tanık Kabini",
			"Üç tanık bir koli etiketi kaydetti. Bunlardan ikisinin bildirdiği etiketi gönderin.",
			fmt.Sprintf("Pilot: %s | Gözcü: %s | Kâtip: %s", votes[0], votes[1], votes[2]),
			"Tam tekrarı arayın.", tags[pick])
	}
}

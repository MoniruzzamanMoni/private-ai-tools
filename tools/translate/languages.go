package translate

import (
	"strings"
	"unicode"
)

// Language is one that the tool can translate.
type Language struct {
	Code string `json:"code"`
	Name string `json:"name"` // for people
	Only string `json:"only"` // "from" when it can't be translated into
	Dir  string `json:"dir"`  // rtl for Arabic and Urdu

	full   string              // for the model, when it isn't Name
	script *unicode.RangeTable // nil means Latin letters
	common string              // frequent short words, to tell Latin languages apart
}

const banglish = "bn-Latn"

// Languages in the order of the menus.
var Languages = []Language{
	{Code: "bn", Name: "Bangla", full: "Bengali", script: unicode.Bengali},
	{Code: "en", Name: "English", common: "the and is are was were you your we our they this that with for from have has not will would can please of to in on it be at by"},
	{Code: banglish, Name: "Bangla in English letters", Only: "from", full: "Bengali written in Latin letters (Banglish)", common: "ami tumi apni amar tomar apnar amra tomra ache achi acho nai nei hobe korbo korben koro kal aj ajke kemon bhalo valo jabo asbo parbo ki kobe kothay keno theke jonno ekta khub taka bhai apu dekha bolo bolen lagbe pathao pathan"},
	{Code: "ar", Name: "Arabic", Dir: "rtl", script: unicode.Arabic},
	{Code: "zh", Name: "Chinese", full: "Chinese (Simplified)", script: unicode.Han},
	{Code: "nl", Name: "Dutch", common: "de het een en is zijn van voor niet met dat die deze dit u uw jij je wij we ik naar op te bij wordt hebben heeft kunt graag aan ook maar om"},
	{Code: "fr", Name: "French", common: "le la les un une et est sont de des du vous votre nous notre je il elle ne pas pour avec dans sur ce cette que qui au aux par plus"},
	{Code: "de", Name: "German", common: "der die das und ist sind ein eine nicht sie ihr ihre wir ich mit für von zu den dem im am auf bitte werden wird haben hat auch oder bei"},
	{Code: "hi", Name: "Hindi", script: unicode.Devanagari},
	{Code: "id", Name: "Indonesian", common: "yang dan di ini itu tidak untuk dengan dari anda saya kami akan ada pada ke adalah bisa sudah kita"},
	{Code: "it", Name: "Italian", common: "il lo la gli le un una e è sono di del della che non per con si il suo sua noi voi questo questa alla nel ma"},
	{Code: "ja", Name: "Japanese", script: unicode.Hiragana},
	{Code: "ko", Name: "Korean", script: unicode.Hangul},
	{Code: "pl", Name: "Polish", common: "i w na nie jest się do to że z są jak ale dla od pan pani proszę o po przez tym oraz"},
	{Code: "pt", Name: "Portuguese", common: "o a os as um uma e é são de do da dos das não para com em no na que você seu sua nós por mais ao"},
	{Code: "ru", Name: "Russian", script: unicode.Cyrillic},
	{Code: "es", Name: "Spanish", common: "el la los las un una y es son de del que no para con en por su sus usted nosotros está este esta al se lo como más"},
	{Code: "tr", Name: "Turkish", common: "ve bir bu için ile de da değil var yok çok ne siz biz ben olarak daha kadar gibi lütfen sizin"},
	{Code: "ur", Name: "Urdu", Dir: "rtl", script: unicode.Arabic},
}

func language(code string) *Language {
	for i := range Languages {
		if Languages[i].Code == code {
			return &Languages[i]
		}
	}
	return nil
}

func (l *Language) model() string {
	if l.full != "" {
		return l.full
	}
	return l.Name
}

// letters counts the letters of each script. Japanese is any text with kana.
func letters(text string) (by map[string]int, all int) {
	by = map[string]int{}
	for _, r := range text {
		if !unicode.IsLetter(r) {
			continue
		}
		all++
		switch {
		case unicode.In(r, unicode.Latin):
			by["latin"]++
		case unicode.In(r, unicode.Hiragana, unicode.Katakana):
			by["ja"]++
		case unicode.In(r, unicode.Arabic):
			by["ar"]++
			if strings.ContainsRune("ٹڈڑںےھہ", r) {
				by["ur"]++
			}
		default:
			for _, l := range Languages {
				if l.script != nil && unicode.Is(l.script, r) {
					by[l.Code]++
					break
				}
			}
		}
	}
	return by, all
}

// Detect finds the language of a text by its letters and its most common
// words, without a model. It returns an empty string when it can't tell.
func Detect(text string) string {
	text = reLink.ReplaceAllString(text, " ")
	by, all := letters(text)
	if all == 0 {
		return ""
	}
	if by["ja"]*20 > all {
		return "ja"
	}
	if by["ar"]*3 > all {
		if by["ur"]*40 > by["ar"] {
			return "ur"
		}
		return "ar"
	}
	// A Bangla text often has English words in it, and hardly ever the other way round.
	for _, code := range []string{"bn", "hi", "zh", "ko", "ru"} {
		if by[code]*3 > all {
			return code
		}
	}
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsMark(r) })
	best, most, second := "", 0, 0
	for _, l := range Languages {
		if l.common == "" {
			continue
		}
		n := 0
		list := " " + l.common + " "
		for _, w := range words {
			if strings.Contains(list, " "+w+" ") {
				n++
			}
		}
		if n > most {
			best, most, second = l.Code, n, most
		} else if n > second {
			second = n
		}
	}
	if most == 0 || most == second {
		return ""
	}
	return best
}

// spoken says whether a text can be in this language: the letters must fit,
// and for Latin letters the common words mustn't point to the source language.
func spoken(text string, to, from *Language) bool {
	text = reLink.ReplaceAllString(text, " ")
	by, all := letters(text)
	if all < 4 {
		return true // a number, a code or a name
	}
	switch {
	case to.Code == "ja":
		return (by["ja"]+by["zh"])*2 > all
	case to.script == unicode.Arabic:
		return by["ar"]*2 > all
	case to.script != nil:
		return by[to.Code]*2 > all
	}
	return by["latin"]*2 > all && !(from.script == nil && Detect(text) == from.Code)
}

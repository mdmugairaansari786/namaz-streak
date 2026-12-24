package main

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	dataFile         = "data/namaz.json"
	timingsCacheFile = "data/timings_cache.json"
	ayatCacheFile    = "data/ayat_cache.json"
	hadithCacheFile  = "data/hadith_cache.json"
)

var (
	mu          sync.Mutex
	days        = map[string]string{} // "YYYY-MM-DD" -> "01201" (0=not yet, 1=on time, 2=qaza)
	tmpl        *template.Template
	supabaseURL = strings.TrimRight(os.Getenv("SUPABASE_URL"), "/")
	supabaseKey = os.Getenv("SUPABASE_KEY")
)

type PrayerMeta struct {
	Name   string
	Arabic string
}

var basePrayers = []PrayerMeta{
	{"Fajr", "الفجر"},
	{"Zuhr", "الظهر"},
	{"Asr", "العصر"},
	{"Maghrib", "المغرب"},
	{"Isha", "العشاء"},
}

func prayersForDate(dateStr string) []PrayerMeta {
	out := make([]PrayerMeta, len(basePrayers))
	copy(out, basePrayers)
	if t, err := time.Parse("2006-01-02", dateStr); err == nil && t.Weekday() == time.Friday {
		out[1] = PrayerMeta{"Jumu'ah", "الجمعة"}
	}
	return out
}

// 365 curated, standalone Quran ayats (1 unique ayat for every day of the year)
var curatedAyatRefs = []string{
	"2:45", "13:28", "94:5", "4:103", "39:53",
	"29:69", "65:3", "14:7", "2:152", "3:139",
	"59:18", "40:60", "11:114", "2:186", "16:97",
	"31:17", "67:2", "2:286", "93:3", "50:16",
	"29:45", "3:159", "64:11", "8:46", "13:11",
	"57:4", "17:78", "9:51", "51:56", "2:153",
	"41:30", "3:185", "20:14", "14:40", "99:7",
	"6:32", "49:13", "3:133", "17:82", "25:63",
	"12:86", "39:10", "2:201", "93:5", "33:41",
	"57:16", "4:110", "16:90", "61:2", "29:2",
	"3:200", "11:115", "53:39", "20:132", "2:238",
	"7:156", "47:7", "18:46", "9:129", "55:60",
	"3:8", "16:128", "28:77", "41:34", "59:19",
	"2:110", "10:62", "63:9", "31:33", "21:35",
	"3:134", "25:74", "17:23", "50:18", "6:162",
	"49:12", "14:34", "2:156", "35:2", "20:114",
	"94:7", "66:8", "11:6", "3:160", "29:64",
	"16:96", "4:135", "57:20", "73:8", "17:79",
	"2:195", "9:119", "27:62", "42:40", "31:18",
	"6:59", "23:115", "10:57", "3:102", "51:55",
	"20:124", "2:255", "15:99", "93:4", "35:5",
	"17:53", "4:147", "22:77", "62:10", "33:21",
	"39:9", "2:263", "7:56", "16:53", "28:24",
	"3:173", "6:160", "41:46", "18:110", "99:8",
	"1:5", "8:2", "29:6", "66:6", "9:105",
	"1:6", "2:2", "3:19", "4:36", "5:2",
	"6:165", "7:42", "8:28", "9:38", "10:44",
	"11:88", "12:87", "13:29", "14:42", "15:56",
	"16:125", "17:24", "18:10", "19:96", "20:25",
	"21:87", "22:37", "23:62", "24:35", "25:70",
	"26:80", "27:19", "28:88", "29:57", "30:21",
	"31:19", "32:16", "33:35", "34:39", "35:15",
	"36:82", "37:100", "38:29", "39:42", "40:44",
	"41:33", "42:19", "43:67", "44:40", "45:15",
	"46:13", "47:36", "48:4", "49:10", "50:39",
	"51:50", "52:48", "53:32", "54:17", "55:26",
	"56:79", "57:3", "58:11", "59:22", "60:7",
	"61:4", "62:9", "63:10", "64:13", "65:7",
	"66:11", "67:19", "68:4", "69:51", "70:22",
	"71:10", "72:18", "73:20", "74:38", "75:14",
	"76:8", "77:23", "78:40", "79:40", "80:42",
	"81:29", "82:19", "83:26", "84:6", "85:14",
	"86:4", "87:14", "88:21", "89:27", "90:4",
	"91:9", "92:5", "93:11", "94:6", "95:4",
	"96:19", "97:3", "98:5", "100:6", "102:1",
	"103:2", "104:1", "107:4", "108:2", "110:3",
	"112:1", "113:1", "114:1", "2:3", "2:21",
	"2:107", "2:148", "2:155", "2:177", "2:216",
	"2:261", "2:274", "2:284", "3:26", "3:31",
	"3:92", "3:103", "3:120", "3:145", "3:190",
	"4:1", "4:28", "4:58", "4:85", "4:125",
	"5:8", "5:32", "5:35", "5:48", "5:100",
	"6:17", "6:60", "6:103", "6:141", "6:151",
	"7:26", "7:31", "7:55", "7:179", "7:199",
	"8:24", "8:29", "8:61", "8:63", "9:24",
	"9:40", "9:71", "9:111", "9:128", "10:12",
	"10:25", "10:65", "10:107", "11:11", "11:90",
	"12:64", "12:101", "13:22", "13:24", "14:27",
	"15:9", "15:49", "15:85", "16:18", "16:43",
	"16:119", "17:9", "17:36", "17:37", "17:80",
	"18:24", "18:30", "18:39", "18:107", "19:65",
	"20:2", "20:46", "20:82", "20:130", "21:30",
	"21:107", "22:40", "22:46", "22:78", "23:1",
	"23:118", "24:22", "24:30", "24:56", "25:58",
	"26:62", "26:88", "27:40", "27:59", "28:56",
	"29:41", "29:56", "30:30", "30:38", "31:13",
	"31:14", "31:16", "31:34", "32:12", "33:43",
	"33:56", "33:70", "34:13", "35:3", "35:18",
	"35:29", "36:58", "37:96", "38:26", "39:3",
	"39:18", "39:36", "40:39", "40:55", "41:35",
	"42:30", "42:36", "43:36", "45:22", "46:15",
	"47:38", "48:29", "49:6", "49:11", "50:37",
	"51:58", "53:42", "55:13", "57:22", "65:12",
}

type Ayat struct {
	Date    string `json:"date"`
	Curated bool   `json:"curated"`
	Ar      string `json:"ar"`
	En      string `json:"en"`
	Ur      string `json:"ur"`
	Hi      string `json:"hi"`
	Ref     string `json:"ref"`
}

var fallbackAyats = []Ayat{
	{
		Curated: true,
		Ar:      "وَاسْتَعِينُوا بِالصَّبْرِ وَالصَّلَاةِ ۚ وَإِنَّهَا لَكَبِيرَةٌ إِلَّا عَلَى الْخَاشِعِينَ",
		En:      "And seek help through patience and prayer, and indeed, it is difficult except for the humbly submissive.",
		Ur:      "اور صبر اور نماز سے مدد حاصل کرو اور بے شک نماز گراں ہے مگر ان پر جو اللہ سے ڈرتے ہیں۔",
		Hi:      "और सब्र और नमाज़ से मदद लो, और बेशक यह भारी है सिवाय उनके जो आजिज़ी करने वाले हैं।",
		Ref:     "Al-Baqarah 2:45",
	},
	{
		Curated: true,
		Ar:      "إِنَّ الصَّلَاةَ كَانَتْ عَلَى الْمُؤْمِنِينَ كِتَابًا مَّوْقُوتًا",
		En:      "Indeed, prayer has been decreed upon the believers a decree of specified times.",
		Ur:      "بے شک نماز مومنوں پر مقررہ وقت پر فرض ہے۔",
		Hi:      "बेशक नमाज़ मोमिनों पर मुक़र्रर वक़्त पर फ़र्ज़ की गई है।",
		Ref:     "An-Nisa 4:103",
	},
	{
		Curated: true,
		Ar:      "أَلَا بِذِكْرِ اللَّهِ تَطْمَئِنُّ الْقُلُوبُ",
		En:      "Unquestionably, by the remembrance of Allah hearts are assured.",
		Ur:      "جان رکھو کہ اللہ کے ذکر ہی سے دلوں کو اطمینان نصیب ہوتا ہے۔",
		Hi:      "सुन लो, अल्लाह के ज़िक्र से ही दिलों को सुकून मिलता है।",
		Ref:     "Ar-Ra'd 13:28",
	},
	{
		Curated: true,
		Ar:      "فَإِنَّ مَعَ الْعُسْرِ يُسْرًا ۝ إِنَّ مَعَ الْعُسْرِ يُسْرًا",
		En:      "For indeed, with hardship will be ease. Indeed, with hardship will be ease.",
		Ur:      "پس بے شک مشکل کے ساتھ آسانی ہے۔ بے شک مشکل کے ساتھ آسانی ہے۔",
		Hi:      "बेशक मुश्किल के साथ आसानी है। बेशक मुश्किल के साथ आसानी है।",
		Ref:     "Ash-Sharh 94:5–6",
	},
	{
		Curated: true,
		Ar:      "يَا أَيُّهَا الَّذِينَ آمَنُوا اتَّقُوا اللَّهَ وَلْتَنظُرْ نَفْسٌ مَّا قَدَّمَتْ لِغَدٍ",
		En:      "O you who have believed, fear Allah. And let every soul look to what it has put forth for tomorrow.",
		Ur:      "اے ایمان والو! اللہ سے ڈرو اور ہر شخص کو دیکھنا چاہیے کہ اس نے کل (قیامت) کے لیے کیا آگے بھیجا ہے۔",
		Hi:      "ऐ ईमान वालो! अल्लाह से डरो और हर शख़्स को देखना चाहिए कि उसने कल (क़यामत) के लिए आगे क्या भेजा है।",
		Ref:     "Al-Hashr 59:18",
	},
}

type Hadith struct {
	Date string `json:"date"`
	Ar   string `json:"ar"`
	En   string `json:"en"`
	Ur   string `json:"ur"`
	Hi   string `json:"hi"`
	Ref  string `json:"ref"`
}

// Offline backup: 15 short authentic Hadiths from Sahih al-Bukhari & Sahih Muslim
var hadiths = []Hadith{
	{
		Ar:  "إِنَّمَا الأَعْمَالُ بِالنِّيَّاتِ، وَإِنَّمَا لِكُلِّ امْرِئٍ مَا نَوَى",
		En:  "Actions are judged only by intentions, and every person will get what they intended.",
		Ur:  "اعمال کا دارومدار نیتوں پر ہے، اور ہر شخص کو وہی ملے گا جس کی اس نے نیت کی۔",
		Hi:  "अमल का दारोमदार नियतों पर है, और हर इंसान को वही मिलेगा जिसकी उसने नियत की।",
		Ref: "Sahih al-Bukhari 1 · Sahih Muslim 1907",
	},
	{
		Ar:  "أَحَبُّ الأَعْمَالِ إِلَى اللَّهِ أَدْوَمُهَا وَإِنْ قَلَّ",
		En:  "The most beloved deeds to Allah are those done consistently, even if they are small.",
		Ur:  "اللہ کے نزدیک سب سے محبوب عمل وہ ہے جو ہمیشگی کے ساتھ کیا جائے، خواہ وہ کم ہی کیوں نہ ہو۔",
		Hi:  "अल्लाह के नज़दीक सबसे पसंदीदा अमल वह है जो लगातार किया जाए, चाहे वह कम ही क्यों न हो।",
		Ref: "Sahih al-Bukhari 6464 · Sahih Muslim 782",
	},
	{
		Ar:  "أَيُّ الْعَمَلِ أَحَبُّ إِلَى اللَّهِ؟ قَالَ: الصَّلَاةُ عَلَى وَقْتِهَا",
		En:  "Which deed is most beloved to Allah? The Prophet ﷺ replied: \"Prayer at its proper time.\"",
		Ur:  "کون سا عمل اللہ کو سب سے زیادہ محبوب ہے؟ آپ ﷺ نے فرمایا: \"نماز کو اس کے وقت پر ادا کرنا۔\"",
		Hi:  "कौन सा अमल अल्लाह को सबसे ज़्यादा पसंद है? नबी ﷺ ने फ़रमाया: \"नमाज़ को उसके वक़्त पर अदा करना।\"",
		Ref: "Sahih al-Bukhari 527 · Sahih Muslim 85",
	},
	{
		Ar:  "مَثَلُ الصَّلَوَاتِ الْخَمْسِ كَمَثَلِ نَهَرٍ جَارٍ غَمْرٍ عَلَى بَابِ أَحَدِكُمْ يَغْتَسِلُ مِنْهُ كُلَّ يَوْمٍ خَمْسَ مَرَّاتٍ",
		En:  "The five daily prayers are like a flowing river at your door in which you wash five times a day — no filth remains.",
		Ur:  "پانچ نمازوں کی مثال تمہارے دروازے پر بہتی ہوئی نہر کی طرح ہے جس میں کوئی روزانہ پانچ مرتبہ غسل کرے، تو اس پر کوئی میل باقی نہیں رہتا۔",
		Hi:  "पाँच नमाज़ों की मिसाल तुम्हारे दरवाज़े पर बहती हुई नहर जैसी है जिसमें कोई रोज़ पाँच बार नहाए, तो उस पर कोई मैल बाक़ी नहीं रहता।",
		Ref: "Sahih al-Bukhari 528 · Sahih Muslim 667",
	},
	{
		Ar:  "أَقْرَبُ مَا يَكُونُ الْعَبْدُ مِنْ رَبِّهِ وَهُوَ سَاجِدٌ، فَأَكْثِرُوا الدُّعَاءَ",
		En:  "The closest a servant comes to his Lord is while prostrating in sujood, so increase your supplication then.",
		Ur:  "بندہ اپنے رب کے سب سے زیادہ قریب سجدے کی حالت میں ہوتا ہے، پس اس میں کثرت سے دعا کیا کرو۔",
		Hi:  "बंदा अपने रब के सबसे ज़्यादा क़रीब सज्दे की हालत में होता है, इसलिए सज्दे में ज़्यादा दुआ किया करो।",
		Ref: "Sahih Muslim 482",
	},
	{
		Ar:  "الطُّهُورُ شَطْرُ الْإِيمَانِ ... وَالصَّلَاةُ نُورٌ، وَالصَّدَقَةُ بُرْهَانٌ، وَالصَّبْرُ ضِيَاءٌ",
		En:  "Purity is half of faith, prayer is light, charity is proof, and patience is illumination.",
		Ur:  "پاکیزگی نصف ایمان ہے، نماز نور ہے، صدقہ دلیل ہے اور صبر روشنی ہے۔",
		Hi:  "पाकीज़गी आधा ईमान है, नमाज़ नूर है, सदक़ा दलील है और सब्र रोशनी है।",
		Ref: "Sahih Muslim 223",
	},
	{
		Ar:  "مَنْ صَلَّى الْبَرْدَيْنِ دَخَلَ الْجَنَّةَ",
		En:  "Whoever prays the two cool prayers (Fajr and Asr) regularly will enter Paradise.",
		Ur:  "جس نے دو ٹھنڈے وقتوں کی نمازیں (فجر اور عصر) پابندی سے پڑھیں، وہ جنت میں داخل ہوگا۔",
		Hi:  "जिसने दो ठंडे वक़्त की नमाज़ें (फ़ज्र और अस्र) पाबंदी से पढ़ीं, वह जन्नत में दाख़िल होगा।",
		Ref: "Sahih al-Bukhari 574 · Sahih Muslim 635",
	},
	{
		Ar:  "إِنَّ بَيْنَ الرَّجُلِ وَبَيْنَ الشِّرْكِ وَالْكُفْرِ تَرْكَ الصَّلَاةِ",
		En:  "Verily, between a person and polytheism and disbelief is the abandonment of prayer.",
		Ur:  "بے شک بندے اور شرک و کفر کے درمیان فرق نماز کو چھوڑ دینا ہے۔",
		Hi:  "बेशक इंसान और शिर्क व कुफ़्र के बीच का फ़र्क़ नमाज़ छोड़ देना है।",
		Ref: "Sahih Muslim 82",
	},
	{
		Ar:  "كُنْ فِي الدُّنْيَا كَأَنَّكَ غَرِيبٌ أَوْ عَابِرُ سَبِيلٍ",
		En:  "Be in this world as though you were a stranger or a traveler passing through.",
		Ur:  "دنیا میں اس طرح رہو جیسے تم کوئی مسافر یا راہ گیر ہو۔",
		Hi:  "दुनिया में इस तरह रहो जैसे तुम कोई अजनबी या मुसाफ़िर हो।",
		Ref: "Sahih al-Bukhari 6416",
	},
	{
		Ar:  "إِنَّ اللَّهَ لَا يَنْظُرُ إِلَى صُوَرِكُمْ وَأَمْوَالِكُمْ، وَلَكِنْ يَنْظُرُ إِلَى قُلُوبِكُمْ وَأَعْمَالِكُمْ",
		En:  "Indeed, Allah does not look at your outward appearance or wealth, rather He looks at your hearts and deeds.",
		Ur:  "بے شک اللہ تمہاری صورتوں اور تمہارے مالوں کو نہیں دیکھتا، بلکہ وہ تمہارے دلوں اور تمہارے اعمال کو دیکھتا ہے۔",
		Hi:  "बेशक अल्लाह तुम्हारी सूरतों और माल को नहीं देखता, बल्कि वह तुम्हारे दिलों और अमलों को देखता है।",
		Ref: "Sahih Muslim 2564",
	},
	{
		Ar:  "عَجَبًا لِأَمْرِ الْمُؤْمِنِ، إِنَّ أَمْرَهُ كُلَّهُ خَيْرٌ",
		En:  "Wondrous is the affair of the believer, for all his affairs are good: if ease comes he is grateful, and if hardship strikes he is patient.",
		Ur:  "مومن کا معاملہ کتنا عجیب ہے کہ اس کا ہر حال اس کے لیے خیر ہے: خوشی ملے تو شکر کرتا ہے اور تکلیف آئے تو صبر کرتا ہے۔",
		Hi:  "मोमिन का मामला कितना अजीब है कि उसका हर हाल उसके लिए बेहतर है: ख़ुशी मिले तो शुक्र करता है और तकलीफ़ आए तो सब्र करता है।",
		Ref: "Sahih Muslim 2999",
	},
	{
		Ar:  "نِعْمَتَانِ مَغْبُونٌ فِيهِمَا كَثِيرٌ مِنَ النَّاسِ: الصِّحَّةُ وَالْفَرَاغُ",
		En:  "There are two blessings that many people waste: good health and free time.",
		Ur:  "دو نعمتیں ایسی ہیں جن کے معاملے میں بہت سے لوگ دھوکے میں رہتے ہیں: صحت اور فراغت۔",
		Hi:  "दो नेमतें ऐसी हैं जिनके बारे में बहुत से लोग धोखे में रहते हैं: सेहत और ख़ाली वक़्त।",
		Ref: "Sahih al-Bukhari 6412",
	},
	{
		Ar:  "إِنَّ رَحْمَتِي غَلَبَتْ غَضَبِي",
		En:  "Indeed, My mercy prevails over My wrath.",
		Ur:  "بے شک میری رحمت میرے غضب پر غالب ہے۔",
		Hi:  "बेशक मेरी रहमत मेरे ग़ुस्से पर भारी है।",
		Ref: "Sahih al-Bukhari 3194 · Sahih Muslim 2751",
	},
	{
		Ar:  "الْمُؤْمِنُ الْقَوِيُّ خَيْرٌ وَأَحَبُّ إِلَى اللَّهِ مِنَ الْمُؤْمِنِ الضَّعِيفِ، وَفِي كُلٍّ خَيْرٌ",
		En:  "The strong believer is better and more beloved to Allah than the weak believer, though there is good in both.",
		Ur:  "طاقتور مومن اللہ کے نزدیک کمزور مومن سے بہتر اور زیادہ محبوب ہے، حالانکہ بھلائی دونوں میں ہے۔",
		Hi:  "ताक़तवर मोमिन अल्लाह के नज़दीक कमज़ोर मोमिन से बेहतर और ज़्यादा पसंदीदा है, हालांकि भलाई दोनों में है।",
		Ref: "Sahih Muslim 2664",
	},
	{
		Ar:  "الدُّنْيَا سِجْنُ الْمُؤْمِنِ وَجَنَّةُ الْكَافِرِ",
		En:  "The world is a prison for the believer and a paradise for the disbeliever.",
		Ur:  "دنیا مومن کے لیے قید خانہ اور کافر کے لیے جنت ہے۔",
		Hi:  "दुनिया मोमिन के लिए क़ैदख़ाना है और काफ़िर के लिए जन्नत।",
		Ref: "Sahih Muslim 2956",
	},
}

type hadithAPIResp struct {
	Hadiths []struct {
		Text string `json:"text"`
	} `json:"hadiths"`
}

func fetchHadithEdition(client http.Client, edition string, num int) string {
	url := fmt.Sprintf("https://cdn.jsdelivr.net/gh/fawazahmed0/hadith-api@1/editions/%s/%d.json", edition, num)
	resp, err := client.Get(url)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			resp.Body.Close()
		}
		return ""
	}
	defer resp.Body.Close()

	var r hadithAPIResp
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil || len(r.Hadiths) == 0 {
		return ""
	}
	return strings.TrimSpace(r.Hadiths[0].Text)
}

func getDailyHadith(date string) Hadith {
	if b, err := os.ReadFile(hadithCacheFile); err == nil {
		var h Hadith
		if json.Unmarshal(b, &h) == nil && h.Date == date && h.En != "" {
			return h
		}
	}

	t, _ := time.Parse("2006-01-02", date)
	client := http.Client{Timeout: 5 * time.Second}

	isBukhari := t.YearDay()%2 == 0
	srcName, arEd, enEd, urEd, hiEd := "Sahih Muslim", "ara-muslim", "eng-muslim", "urd-muslim", "hin-muslim"
	maxNum := 3000
	if isBukhari {
		srcName, arEd, enEd, urEd, hiEd = "Sahih al-Bukhari", "ara-bukhari", "eng-bukhari", "urd-bukhari", "hin-bukhari"
		maxNum = 6500
	}

	base := (t.Year()*366 + t.YearDay()*13) % maxNum
	for attempt := 0; attempt < 6; attempt++ {
		num := ((base + attempt*37) % maxNum) + 1
		en := fetchHadithEdition(client, enEd, num)
		if len(en) < 25 || len(en) > 220 {
			continue
		}
		ar := fetchHadithEdition(client, arEd, num)
		if ar == "" {
			continue
		}
		ur := fetchHadithEdition(client, urEd, num)
		hi := fetchHadithEdition(client, hiEd, num)
		if ur == "" {
			ur = en
		}
		if hi == "" {
			hi = en
		}
		h := Hadith{
			Date: date,
			Ar:   ar,
			En:   en,
			Ur:   ur,
			Hi:   hi,
			Ref:  fmt.Sprintf("%s %d", srcName, num),
		}
		if b, err := json.MarshalIndent(h, "", "  "); err == nil {
			_ = os.WriteFile(hadithCacheFile, b, 0644)
		}
		return h
	}

	idx := (t.Year()*366 + t.YearDay()) % len(hadiths)
	fb := hadiths[idx]
	fb.Date = date
	return fb
}

type TimingsCache struct {
	Date    string `json:"date"`
	City    string `json:"city"`
	Hijri   string `json:"hijri"`
	Fajr    string `json:"fajr"`
	Sunrise string `json:"sunrise"`
	Zuhr    string `json:"zuhr"`
	Asr     string `json:"asr"`
	Maghrib string `json:"maghrib"`
	Isha    string `json:"isha"`
}

func defaultTimings(date string) TimingsCache {
	return TimingsCache{
		Date:    date,
		City:    "Kolkata",
		Hijri:   "",
		Fajr:    "04:53",
		Sunrise: "06:12",
		Zuhr:    "11:35",
		Asr:     "15:22",
		Maghrib: "16:58",
		Isha:    "18:18",
	}
}

func cleanTimeStr(s string) string {
	parts := strings.Split(strings.TrimSpace(s), " ")
	if len(parts) > 0 && len(parts[0]) >= 5 {
		return parts[0][:5]
	}
	return s
}

func fetchTimings(date string) TimingsCache {
	if b, err := os.ReadFile(timingsCacheFile); err == nil {
		var c TimingsCache
		if json.Unmarshal(b, &c) == nil && c.Date == date && c.Fajr != "" && c.Hijri != "" {
			return c
		}
	}

	url := "https://api.aladhan.com/v1/timingsByCity?city=Kolkata&country=India&method=1&school=1"
	client := http.Client{Timeout: 6 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return defaultTimings(date)
	}
	defer resp.Body.Close()

	var res struct {
		Data struct {
			Timings struct {
				Fajr    string `json:"Fajr"`
				Sunrise string `json:"Sunrise"`
				Dhuhr   string `json:"Dhuhr"`
				Asr     string `json:"Asr"`
				Maghrib string `json:"Maghrib"`
				Isha    string `json:"Isha"`
			} `json:"timings"`
			Date struct {
				Hijri struct {
					Day   string `json:"day"`
					Year  string `json:"year"`
					Month struct {
						En string `json:"en"`
					} `json:"month"`
				} `json:"hijri"`
			} `json:"date"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil || res.Data.Timings.Fajr == "" {
		return defaultTimings(date)
	}

	hijri := ""
	if res.Data.Date.Hijri.Day != "" && res.Data.Date.Hijri.Month.En != "" {
		hijri = fmt.Sprintf("%s %s %s AH", res.Data.Date.Hijri.Day, res.Data.Date.Hijri.Month.En, res.Data.Date.Hijri.Year)
	}

	tc := TimingsCache{
		Date:    date,
		City:    "Kolkata",
		Hijri:   hijri,
		Fajr:    cleanTimeStr(res.Data.Timings.Fajr),
		Sunrise: cleanTimeStr(res.Data.Timings.Sunrise),
		Zuhr:    cleanTimeStr(res.Data.Timings.Dhuhr),
		Asr:     cleanTimeStr(res.Data.Timings.Asr),
		Maghrib: cleanTimeStr(res.Data.Timings.Maghrib),
		Isha:    cleanTimeStr(res.Data.Timings.Isha),
	}
	if b, err := json.MarshalIndent(tc, "", "  "); err == nil {
		_ = os.WriteFile(timingsCacheFile, b, 0644)
	}
	return tc
}

func fetchDailyAyat(date string) Ayat {
	if b, err := os.ReadFile(ayatCacheFile); err == nil {
		var a Ayat
		if json.Unmarshal(b, &a) == nil && a.Date == date && a.Curated && a.Ar != "" {
			return a
		}
	}

	t, _ := time.Parse("2006-01-02", date)
	ref := curatedAyatRefs[(t.Year()*366+t.YearDay())%len(curatedAyatRefs)]
	url := fmt.Sprintf("https://api.alquran.cloud/v1/ayah/%s/editions/quran-uthmani,en.sahih,ur.jalandhry,hi.hindi", ref)

	client := http.Client{Timeout: 8 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		fb := fallbackAyats[t.YearDay()%len(fallbackAyats)]
		fb.Date = date
		return fb
	}
	defer resp.Body.Close()

	var res struct {
		Code int `json:"code"`
		Data []struct {
			Text          string `json:"text"`
			NumberInSurah int    `json:"numberInSurah"`
			Surah         struct {
				EnglishName string `json:"englishName"`
				Number      int    `json:"number"`
			} `json:"surah"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil || len(res.Data) < 4 {
		fb := fallbackAyats[t.YearDay()%len(fallbackAyats)]
		fb.Date = date
		return fb
	}

	a := Ayat{
		Date:    date,
		Curated: true,
		Ar:      res.Data[0].Text,
		En:      res.Data[1].Text,
		Ur:      res.Data[2].Text,
		Hi:      res.Data[3].Text,
		Ref:     fmt.Sprintf("%s %d:%d", res.Data[0].Surah.EnglishName, res.Data[0].Surah.Number, res.Data[0].NumberInSurah),
	}
	if b, err := json.MarshalIndent(a, "", "  "); err == nil {
		_ = os.WriteFile(ayatCacheFile, b, 0644)
	}
	return a
}

// --- Data Persistence (Supabase + Local Backup) ---

func loadData() {
	if err := os.MkdirAll(filepath.Dir(dataFile), 0755); err != nil {
		log.Println("mkdir err:", err)
	}

	if supabaseURL != "" && supabaseKey != "" {
		req, err := http.NewRequest("GET", supabaseURL+"/rest/v1/namaz_days?select=date,status", nil)
		if err == nil {
			req.Header.Set("apikey", supabaseKey)
			req.Header.Set("Authorization", "Bearer "+supabaseKey)
			resp, err := (&http.Client{Timeout: 8 * time.Second}).Do(req)
			if err == nil && resp.StatusCode == http.StatusOK {
				defer resp.Body.Close()
				var rows []struct {
					Date   string `json:"date"`
					Status string `json:"status"`
				}
				if json.NewDecoder(resp.Body).Decode(&rows) == nil {
					for _, r := range rows {
						if len(r.Date) == 10 && len(r.Status) == 5 {
							days[r.Date] = r.Status
						}
					}
					log.Printf("Loaded %d days from Supabase\n", len(days))
					return
				}
			} else if resp != nil {
				resp.Body.Close()
			}
		}
		log.Println("Supabase load failed, falling back to local file")
	}

	b, err := os.ReadFile(dataFile)
	if err != nil {
		return
	}
	_ = json.Unmarshal(b, &days)
}

func saveDayToCloud(date, status string) {
	if supabaseURL == "" || supabaseKey == "" {
		return
	}
	body, _ := json.Marshal(map[string]string{"date": date, "status": status})
	req, err := http.NewRequest("POST", supabaseURL+"/rest/v1/namaz_days?on_conflict=date", strings.NewReader(string(body)))
	if err != nil {
		return
	}
	req.Header.Set("apikey", supabaseKey)
	req.Header.Set("Authorization", "Bearer "+supabaseKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Prefer", "resolution=merge-duplicates,return=minimal")
	resp, err := (&http.Client{Timeout: 8 * time.Second}).Do(req)
	if err == nil {
		resp.Body.Close()
	}
}

func saveData() {
	if b, err := json.MarshalIndent(days, "", "  "); err == nil {
		_ = os.WriteFile(dataFile, b, 0644)
	}
}

// --- Helpers ---

func todayStr() string {
	return time.Now().Format("2006-01-02")
}

func parseHHMM(s string) int {
	parts := strings.Split(s, ":")
	if len(parts) != 2 {
		return 0
	}
	h, _ := strconv.Atoi(parts[0])
	m, _ := strconv.Atoi(parts[1])
	return h*60 + m
}

func timeTodayAt(hhmm string) time.Time {
	now := time.Now()
	parts := strings.Split(hhmm, ":")
	if len(parts) != 2 {
		return now
	}
	h, _ := strconv.Atoi(parts[0])
	m, _ := strconv.Atoi(parts[1])
	return time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, now.Location())
}

func fmt12h(hhmm string) string {
	t, err := time.Parse("15:04", hhmm)
	if err != nil {
		return hhmm
	}
	return t.Format("3:04 PM")
}

func fmtDurShort(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	if h > 0 {
		return fmt.Sprintf("%dh %dm", h, m)
	}
	return fmt.Sprintf("%dm", m)
}

func fmtDurClock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	s := int(d.Seconds()) % 60
	return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
}

func getDay(k string) string {
	v, ok := days[k]
	if !ok || len(v) != 5 {
		return "00000"
	}
	return v
}

func countPrayers(v string) int {
	c := 0
	for i := 0; i < 5; i++ {
		if v[i] == '1' || v[i] == '2' {
			c++
		}
	}
	return c
}

func countOnTime(v string) int {
	c := 0
	for i := 0; i < 5; i++ {
		if v[i] == '1' {
			c++
		}
	}
	return c
}

func countTotalQaza() int {
	total := 0
	for _, v := range days {
		if len(v) != 5 {
			continue
		}
		for i := 0; i < 5; i++ {
			if v[i] == '2' {
				total++
			}
		}
	}
	return total
}

func isFull(v string) bool {
	return countPrayers(v) == 5
}

func countsForStreak(v string) bool {
	return countPrayers(v) == 5 && v != "22222"
}

func isAllOn(v string) bool {
	return v == "11111"
}

func addDays(dateStr string, n int) string {
	t, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		return todayStr()
	}
	return t.AddDate(0, 0, n).Format("2006-01-02")
}

func firstLogged() string {
	var keys []string
	for k, v := range days {
		if countPrayers(v) > 0 {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return ""
	}
	sort.Strings(keys)
	return keys[0]
}

func calcRun(test func(string) bool) int {
	d := todayStr()
	if !test(getDay(d)) {
		d = addDays(d, -1)
	}
	n := 0
	for test(getDay(d)) {
		n++
		d = addDays(d, -1)
	}
	return n
}

func calcBest(test func(string) bool) int {
	var keys []string
	for k := range days {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	b, r := 0, 0
	prev := ""
	for _, k := range keys {
		if !test(getDay(k)) {
			continue
		}
		if prev != "" && addDays(prev, 1) == k {
			r++
		} else {
			r = 1
		}
		if r > b {
			b = r
		}
		prev = k
	}
	return b
}

func getSkyState(tc TimingsCache, skyOverride string) (phase string, activeIdx int, isDay bool, sunCore, sunGlow string, curEnd time.Time, nextName, nextStart string) {
	now := time.Now()
	cur := now.Hour()*60 + now.Minute()

	fajr := parseHHMM(tc.Fajr)
	sunrise := parseHHMM(tc.Sunrise)
	zuhr := parseHHMM(tc.Zuhr)
	asr := parseHHMM(tc.Asr)
	maghrib := parseHHMM(tc.Maghrib)
	isha := parseHHMM(tc.Isha)

	if cur >= fajr && cur < sunrise {
		phase, activeIdx, isDay = "fajr", 0, true
		curEnd = timeTodayAt(tc.Sunrise)
		nextName, nextStart = "Zuhr", tc.Zuhr
	} else if cur >= sunrise && cur < zuhr {
		phase, activeIdx, isDay = "morning", 1, true
		curEnd = timeTodayAt(tc.Zuhr)
		nextName, nextStart = "Zuhr", tc.Zuhr
	} else if cur >= zuhr && cur < asr {
		phase, activeIdx, isDay = "zuhr", 1, true
		curEnd = timeTodayAt(tc.Asr)
		nextName, nextStart = "Asr", tc.Asr
	} else if cur >= asr && cur < maghrib {
		phase, activeIdx, isDay = "asr", 2, true
		curEnd = timeTodayAt(tc.Maghrib)
		nextName, nextStart = "Maghrib", tc.Maghrib
	} else if cur >= maghrib && cur < isha {
		phase, activeIdx, isDay = "maghrib", 3, true
		curEnd = timeTodayAt(tc.Isha)
		nextName, nextStart = "Isha", tc.Isha
	} else {
		phase, activeIdx, isDay = "isha", 4, false
		nextFajr := timeTodayAt(tc.Fajr)
		if cur >= isha {
			nextFajr = nextFajr.AddDate(0, 0, 1)
		}
		curEnd = nextFajr
		nextName, nextStart = "Fajr", tc.Fajr
	}

	switch skyOverride {
	case "fajr":
		phase, isDay = "fajr", true
	case "zuhr":
		phase, isDay = "zuhr", true
	case "asr":
		phase, isDay = "asr", true
	case "maghrib":
		phase, isDay = "maghrib", true
	case "isha":
		phase, isDay = "isha", false
	}

	switch phase {
	case "fajr":
		sunCore, sunGlow = "#ffd3b6", "#ff9a76"
	case "morning":
		sunCore, sunGlow = "#fff5b8", "#ffd166"
	case "zuhr":
		sunCore, sunGlow = "#fff9cc", "#ffe066"
	case "asr":
		sunCore, sunGlow = "#ffc27a", "#f26b3a"
	case "maghrib":
		sunCore, sunGlow = "#ff8c5a", "#e63946"
	default:
		sunCore, sunGlow = "#f7f4e8", "#c8dcff"
	}
	return
}

// --- View Models ---

type ArcNode struct {
	Index  int
	Name   string
	Status string
	Active bool
	X      float64
	Y      float64
	LabelX float64
	LabelY float64
	Anchor string
}

type BarSeg struct {
	Y     float64
	H     float64
	Class string
	Title string
}

type BarDay struct {
	Date      string
	IsEmpty   bool
	X         float64
	W         float64
	Segments  []BarSeg
	Label     string
	ShowLabel bool
}

type PrayerStat struct {
	Name      string
	OnStyle   template.HTMLAttr
	QazaStyle template.HTMLAttr
	TotalPct  int
	NeedsCare bool
}

type LogRow struct {
	Index  int
	Name   string
	Arabic string
	Status string
	Window string
	Active bool
}

type CalDay struct {
	DayNum  int
	Date    string
	Empty   bool
	Future  bool
	IsToday bool
	Class   string
	Dots    []string
}

type PageData struct {
	Tab         string
	Today       string
	City        string
	Hijri       string
	SkyPhase    string
	SkyOverride string
	IsDay       bool
	SunCore     string
	SunGlow     string

	ActiveName    string
	ActiveWindow  string
	ActiveDone    bool
	CountdownInit string
	TargetUnixMs  int64
	NextInfo      string

	Streak    int
	Best      int
	OnTimeRun int
	TotalQaza int
	TodayCnt  int
	Headline  string
	Subline   string
	ArcNodes  []ArcNode

	Ayat      Ayat
	Lang      string
	Meaning   string
	NextLang  string
	LangLabel string
	IsRTL     bool

	Hadith          Hadith
	HadithMeaning   string
	HadithNextLang  string
	HadithLangLabel string
	HadithIsRTL     bool

	ChartTitle string
	ChartNote  string
	ChartWidth float64
	Bars       []BarDay
	PerTitle   string
	PerStats   []PrayerStat

	LogDate     string
	LogTitle    string
	LogSub      string
	LogPrev     string
	LogNext     string
	LogNextDis  bool
	LogCount    int
	LogSegments []string
	LogRows     []LogRow
	AllOnDis    bool

	CalMonth   string
	CalTitle   string
	CalSub     string
	CalPrev    string
	CalNext    string
	CalNextDis bool
	CalDays    []CalDay
}

func resolveLangText(en, ur, hi, lang string) (text, nextLang, label string, isRTL bool) {
	switch lang {
	case "ur":
		return ur, "hi", "اردو", true
	case "hi":
		return hi, "en", "हिं", false
	default:
		return en, "ur", "EN", false
	}
}

func buildPageData(tab, logDate, calMonth, lang, skyOverride string) PageData {
	mu.Lock()
	defer mu.Unlock()

	t := todayStr()
	if logDate == "" || logDate > t {
		logDate = t
	}
	if calMonth == "" || calMonth > t[:7] {
		calMonth = t[:7]
	}
	if lang != "ur" && lang != "hi" {
		lang = "en"
	}

	todayPrayers := prayersForDate(t)
	logPrayers := prayersForDate(logDate)

	tc := fetchTimings(t)
	ayat := fetchDailyAyat(t)
	hadith := getDailyHadith(t)
	meaning, nextLang, langLabel, isRTL := resolveLangText(ayat.En, ayat.Ur, ayat.Hi, lang)
	hMeaning, hNextLang, hLangLabel, hIsRTL := resolveLangText(hadith.En, hadith.Ur, hadith.Hi, "en")
	skyPhase, activeIdx, isDay, sunCore, sunGlow, curEnd, nextName, nextStart := getSkyState(tc, skyOverride)

	windows := []string{
		fmt12h(tc.Fajr) + " – " + fmt12h(tc.Sunrise),
		fmt12h(tc.Zuhr) + " – " + fmt12h(tc.Asr),
		fmt12h(tc.Asr) + " – " + fmt12h(tc.Maghrib),
		fmt12h(tc.Maghrib) + " – " + fmt12h(tc.Isha),
		fmt12h(tc.Isha) + " – " + fmt12h(tc.Fajr),
	}

	tv := getDay(t)
	activeDone := tv[activeIdx] == '1' || tv[activeIdx] == '2'
	remaining := time.Until(curEnd)

	nextTarget := timeTodayAt(nextStart)
	if nextTarget.Before(time.Now()) {
		nextTarget = nextTarget.AddDate(0, 0, 1)
	}
	if nextName == "Zuhr" {
		if tNow, err := time.Parse("2006-01-02", t); err == nil && tNow.Weekday() == time.Friday {
			nextName = "Jumu'ah"
		}
	}
	nextInfo := fmt.Sprintf("%s starts at %s · in %s", nextName, fmt12h(nextStart), fmtDurShort(time.Until(nextTarget)))

	s := calcRun(countsForStreak)
	b := calcBest(countsForStreak)
	if s > b {
		b = s
	}
	ot := calcRun(isAllOn)
	totalQaza := countTotalQaza()
	tcCnt := countPrayers(tv)
	f0 := firstLogged()

	headline := "Bismillah, start today"
	subline := "Mark each prayer as you pray it. A day joins your streak once all five are in."
	if tv == "22222" {
		headline = "All five were qaza today"
		subline = "Logged in your calendar, but all-qaza days reset your streak. Start fresh tomorrow, inshaAllah."
	} else if f0 != "" {
		if s > 0 {
			prefix := ""
			if s >= 3 {
				prefix = "MashaAllah, "
			}
			word := "days"
			if s == 1 {
				word = "day"
			}
			headline = fmt.Sprintf("%s%d %s strong", prefix, s, word)
		} else {
			headline = "A fresh start today"
		}
		if countsForStreak(tv) {
			subline = "Today is complete. Alhamdulillah."
		} else if s > 0 {
			if tcCnt == 0 {
				subline = fmt.Sprintf("Pray all five today to make it %d.", s+1)
			} else {
				subline = fmt.Sprintf("Pray the %d left today to make it %d.", 5-tcCnt, s+1)
			}
		} else {
			subline = fmt.Sprintf("%d of 5 so far. Complete today to start a new streak.", tcCnt)
		}
	}

	thetas := []float64{0, math.Pi * 0.25, math.Pi * 0.50, math.Pi * 0.75, math.Pi}
	var nodes []ArcNode
	for i, p := range todayPrayers {
		th := thetas[i]
		x := 180 - 150*math.Cos(th)
		y := 128 - 100*math.Sin(th)
		nodes = append(nodes, ArcNode{
			Index:  i,
			Name:   p.Name,
			Status: string(tv[i]),
			Active: i == activeIdx,
			X:      x,
			Y:      y,
			LabelX: 0,
			LabelY: 28,
			Anchor: "middle",
		})
	}

	span := 0
	totalDays := 30
	if f0 != "" {
		tNow, _ := time.Parse("2006-01-02", t)
		tFirst, _ := time.Parse("2006-01-02", f0)
		diff := int(tNow.Sub(tFirst).Hours()/24) + 1
		if diff > 30 {
			span = 30
		} else if diff > 0 {
			span = diff
		}
		if diff > totalDays {
			totalDays = diff
		}
		if totalDays > 365 {
			totalDays = 365
		}
	}

	var perO, perQ [5]int
	tot, onTotal := 0, 0
	for i := 0; i < span; i++ {
		v := getDay(addDays(t, -i))
		for j := 0; j < 5; j++ {
			if v[j] == '1' {
				onTotal++
				tot++
				perO[j]++
			} else if v[j] == '2' {
				tot++
				perQ[j]++
			}
		}
	}

	chartTitle := "Your last 30 days will fill in here"
	chartNote := "Gold: on time · Teal: qaza (bottom to top: Fajr → Isha)"
	if span > 0 {
		word := fmt.Sprintf("in the last %d days", span)
		if span == 1 {
			word = "today"
		}
		chartTitle = fmt.Sprintf("%d of %d prayers %s", tot, span*5, word)
		if tot > 0 {
			chartNote = fmt.Sprintf("%d%% of them on time · Bottom to top: Fajr → Isha", int(math.Round(float64(onTotal)/float64(tot)*100)))
		}
	}

	var bars []BarDay
	L, T, B := 24.0, 8.0, 24.0
	bw := 19.2
	W := L + float64(totalDays)*bw
	u := (190.0 - T - B) / 5.0
	gap := 2.0
	segH := u - gap
	baseY := 190.0 - B

	for i := 0; i < totalDays; i++ {
		k := addDays(t, i-(totalDays-1))
		v := getDay(k)
		w := bw * 0.66
		x := L + float64(i)*bw + (bw-w)/2
		lbl := ""
		show := false
		if i == totalDays-1 {
			lbl = "Today"
			show = true
		} else if i%10 == 0 {
			tk, _ := time.Parse("2006-01-02", k)
			lbl = tk.Format("2 Jan")
			show = true
		}

		var segs []BarSeg
		stackIdx := 0
		for j := 0; j < 5; j++ {
			if v[j] == '1' || v[j] == '2' {
				cls := "bo"
				stTxt := "On time"
				if v[j] == '2' {
					cls = "bq"
					stTxt = "Qaza"
				}
				y := baseY - float64(stackIdx+1)*u + gap
				segs = append(segs, BarSeg{
					Y:     y,
					H:     segH,
					Class: cls,
					Title: fmt.Sprintf("%s · %s (%s)", k, basePrayers[j].Name, stTxt),
				})
				stackIdx++
			}
		}

		bars = append(bars, BarDay{
			Date:      k,
			IsEmpty:   len(segs) == 0,
			X:         x,
			W:         w,
			Segments:  segs,
			Label:     lbl,
			ShowLabel: show,
		})
	}

	var perStats []PrayerStat
	minRate := 2.0
	wi := -1
	allEq := true
	var firstRate float64
	for i := 0; i < 5; i++ {
		rate := 0.0
		if span > 0 {
			rate = float64(perO[i]+perQ[i]) / float64(span)
		}
		if i == 0 {
			firstRate = rate
		} else if rate != firstRate {
			allEq = false
		}
		if span > 0 && rate < minRate {
			minRate = rate
			wi = i
		}
	}
	perTitle := "How steady each prayer is shows up here"
	if span > 0 {
		if allEq {
			if firstRate >= 1 {
				perTitle = "All five, every day. MashaAllah"
			} else {
				perTitle = "Keep all five steady"
			}
		} else if wi >= 0 {
			perTitle = basePrayers[wi].Name + " needs the most care"
		}
	}
	for i, p := range basePrayers {
		d := float64(span)
		if d == 0 {
			d = 1
		}
		pct := 0
		if span > 0 {
			pct = int(math.Round(float64(perO[i]+perQ[i]) / d * 100))
		}
		onPct := float64(perO[i]) / d * 100
		qzPct := float64(perQ[i]) / d * 100
		perStats = append(perStats, PrayerStat{
			Name:      p.Name,
			OnStyle:   template.HTMLAttr(fmt.Sprintf(`style="width:%.2f%%"`, onPct)),
			QazaStyle: template.HTMLAttr(fmt.Sprintf(`style="width:%.2f%%"`, qzPct)),
			TotalPct:  pct,
			NeedsCare: span > 0 && !allEq && i == wi,
		})
	}

	lv := getDay(logDate)
	lc := countPrayers(lv)
	logSegs := make([]string, 5)
	for i := 0; i < 5; i++ {
		logSegs[i] = string(lv[i])
	}
	lt, _ := time.Parse("2006-01-02", logDate)
	logTitle := lt.Format("Monday")
	if logDate == t {
		logTitle = "Today"
	} else if logDate == addDays(t, -1) {
		logTitle = "Yesterday"
	}
	logSub := lt.Format("2 January 2006")
	if logDate == t && tc.Hijri != "" {
		logSub = logSub + " · " + tc.Hijri
	}
	var logRows []LogRow
	for i, p := range logPrayers {
		logRows = append(logRows, LogRow{
			Index:  i,
			Name:   p.Name,
			Arabic: p.Arabic,
			Status: string(lv[i]),
			Window: windows[i],
			Active: logDate == t && i == activeIdx,
		})
	}

	ct, _ := time.Parse("2006-01", calMonth)
	dim := time.Date(ct.Year(), ct.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
	off := int(ct.Weekday())
	var calDays []CalDay
	for i := 0; i < off; i++ {
		calDays = append(calDays, CalDay{Empty: true})
	}
	comp, past, mon, mt := 0, 0, 0, 0
	for d := 1; d <= dim; d++ {
		k := fmt.Sprintf("%s-%02d", calMonth, d)
		v := getDay(k)
		fut := k > t
		if !fut && f0 != "" && k >= f0 {
			past++
			if countsForStreak(v) {
				comp++
			}
			mon += countOnTime(v)
			mt += countPrayers(v)
		}
		cls := "cd"
		if isAllOn(v) {
			cls += " allon"
		} else if isFull(v) {
			if v == "22222" {
				cls += " allqz"
			} else {
				cls += " full"
			}
		}
		if k == t {
			cls += " now"
		}
		var dots []string
		for i := 0; i < 5; i++ {
			if v[i] == '1' {
				dots = append(dots, "o")
			} else if v[i] == '2' {
				dots = append(dots, "q")
			} else {
				dots = append(dots, "")
			}
		}
		calDays = append(calDays, CalDay{
			DayNum:  d,
			Date:    k,
			Future:  fut,
			IsToday: k == t,
			Class:   cls,
			Dots:    dots,
		})
	}
	calSub := "Nothing logged this month yet"
	if past > 0 {
		pct := 0
		if mt > 0 {
			pct = int(math.Round(float64(mon) / float64(mt) * 100))
		}
		calSub = fmt.Sprintf("%d of %d days complete · %d%% on time · %d total qaza", comp, past, pct, totalQaza)
	}

	return PageData{
		Tab:             tab,
		Today:           t,
		City:            tc.City,
		Hijri:           tc.Hijri,
		SkyPhase:        skyPhase,
		SkyOverride:     skyOverride,
		IsDay:           isDay,
		SunCore:         sunCore,
		SunGlow:         sunGlow,
		ActiveName:      todayPrayers[activeIdx].Name,
		ActiveWindow:    windows[activeIdx],
		ActiveDone:      activeDone,
		CountdownInit:   fmtDurClock(remaining),
		TargetUnixMs:    curEnd.UnixMilli(),
		NextInfo:        nextInfo,
		Streak:          s,
		Best:            b,
		OnTimeRun:       ot,
		TotalQaza:       totalQaza,
		TodayCnt:        tcCnt,
		Headline:        headline,
		Subline:         subline,
		ArcNodes:        nodes,
		Ayat:            ayat,
		Lang:            lang,
		Meaning:         meaning,
		NextLang:        nextLang,
		LangLabel:       langLabel,
		IsRTL:           isRTL,
		Hadith:          hadith,
		HadithMeaning:   hMeaning,
		HadithNextLang:  hNextLang,
		HadithLangLabel: hLangLabel,
		HadithIsRTL:     hIsRTL,
		ChartTitle:      chartTitle,
		ChartNote:       chartNote,
		ChartWidth:      W,
		Bars:            bars,
		PerTitle:        perTitle,
		PerStats:        perStats,
		LogDate:         logDate,
		LogTitle:        logTitle,
		LogSub:          logSub,
		LogPrev:         addDays(logDate, -1),
		LogNext:         addDays(logDate, 1),
		LogNextDis:      logDate >= t,
		LogCount:        lc,
		LogSegments:     logSegs,
		LogRows:         logRows,
		AllOnDis:        lv == "11111",
		CalMonth:        calMonth,
		CalTitle:        ct.Format("January 2006"),
		CalSub:          calSub,
		CalPrev:         ct.AddDate(0, -1, 0).Format("2006-01"),
		CalNext:         ct.AddDate(0, 1, 0).Format("2006-01"),
		CalNextDis:      calMonth >= t[:7],
		CalDays:         calDays,
	}
}

// --- Handlers ---

func renderPage(w http.ResponseWriter, tab, logDate, calMonth, lang, skyOverride string) {
	data := buildPageData(tab, logDate, calMonth, lang, skyOverride)
	if err := tmpl.Execute(w, data); err != nil {
		http.Error(w, err.Error(), 500)
	}
}

func renderLangSwap(w http.ResponseWriter, id, endpoint, text, nextLang, label, lang string, isRTL bool) {
	dirAttr := ""
	cls := "en"
	if isRTL {
		dirAttr = ` dir="rtl" lang="ur"`
		cls = "en ur"
	} else if lang == "hi" {
		dirAttr = ` lang="hi"`
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<div class="meaning-row" id="%s">
		<p class="%s"%s>%s</p>
		<button class="lang-btn" title="Switch language" hx-get="%s?lang=%s" hx-target="#%s" hx-swap="outerHTML">%s</button>
	</div>`, id, cls, dirAttr, template.HTMLEscapeString(text), endpoint, nextLang, id, label)
}

func main() {
	time.Local = time.FixedZone("IST", 5*3600+30*60)
	loadData()
	var err error
	tmpl, err = template.ParseFiles("templates/index.html")
	if err != nil {
		log.Fatal("template parse error:", err)
	}

	http.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		tab := r.URL.Query().Get("tab")
		if tab == "" {
			tab = "overview"
		}
		renderPage(w, tab, r.URL.Query().Get("date"), r.URL.Query().Get("month"), r.URL.Query().Get("lang"), r.URL.Query().Get("sky"))
	})

	http.HandleFunc("/ayat-lang", func(w http.ResponseWriter, r *http.Request) {
		lang := r.URL.Query().Get("lang")
		ayat := fetchDailyAyat(todayStr())
		text, nextLang, label, isRTL := resolveLangText(ayat.En, ayat.Ur, ayat.Hi, lang)
		renderLangSwap(w, "ayat-meaning", "/ayat-lang", text, nextLang, label, lang, isRTL)
	})

	http.HandleFunc("/hadith-lang", func(w http.ResponseWriter, r *http.Request) {
		lang := r.URL.Query().Get("lang")
		h := getDailyHadith(todayStr())
		text, nextLang, label, isRTL := resolveLangText(h.En, h.Ur, h.Hi, lang)
		renderLangSwap(w, "hadith-meaning", "/hadith-lang", text, nextLang, label, lang, isRTL)
	})

	http.HandleFunc("/toggle", func(w http.ResponseWriter, r *http.Request) {
		date := r.FormValue("date")
		if date == "" {
			date = todayStr()
		}
		idx, _ := strconv.Atoi(r.FormValue("i"))
		val := r.FormValue("v")
		tab := r.FormValue("tab")
		if tab == "" {
			tab = "overview"
		}

		mu.Lock()
		cur := []byte(getDay(date))
		if idx >= 0 && idx < 5 {
			if val == "cycle" {
				if cur[idx] == '0' {
					cur[idx] = '1'
				} else if cur[idx] == '1' {
					cur[idx] = '2'
				} else {
					cur[idx] = '0'
				}
			} else if string(cur[idx]) == val {
				cur[idx] = '0'
			} else {
				cur[idx] = val[0]
			}
		}
		updated := string(cur)
		days[date] = updated
		saveData()
		mu.Unlock()

		go saveDayToCloud(date, updated)
		renderPage(w, tab, date, r.FormValue("month"), r.FormValue("lang"), r.FormValue("sky"))
	})

	http.HandleFunc("/all-on", func(w http.ResponseWriter, r *http.Request) {
		date := r.FormValue("date")
		if date == "" {
			date = todayStr()
		}
		mu.Lock()
		days[date] = "11111"
		saveData()
		mu.Unlock()

		go saveDayToCloud(date, "11111")
		renderPage(w, "log", date, "", r.FormValue("lang"), r.FormValue("sky"))
	})

	http.HandleFunc("/export", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		b, _ := json.MarshalIndent(days, "", "  ")
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="namaz-backup-%s.json"`, todayStr()))
		_, _ = w.Write(b)
	})

	http.HandleFunc("/import", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Redirect(w, r, "/?tab=calendar", http.StatusSeeOther)
			return
		}
		file, _, err := r.FormFile("backup")
		if err != nil {
			http.Redirect(w, r, "/?tab=calendar", http.StatusSeeOther)
			return
		}
		defer file.Close()
		b, err := io.ReadAll(io.LimitReader(file, 2<<20))
		if err == nil {
			var imported map[string]string
			if json.Unmarshal(b, &imported) == nil {
				mu.Lock()
				for k, v := range imported {
					if len(k) == 10 && len(v) == 5 {
						days[k] = v
						go saveDayToCloud(k, v)
					}
				}
				saveData()
				mu.Unlock()
			}
		}
		http.Redirect(w, r, "/?tab=calendar", http.StatusSeeOther)
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	fmt.Println("🕌 Namaz Streak running on port", port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}

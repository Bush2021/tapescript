package app

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Bush2021/mygo-kit"
	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tapescript/internal/engine"
	"tapescript/locales"
)

// TinyASR is one model to the user. In the models folder it is a folder of
// language packs.
const (
	tinyDir   = "tinyasr"
	tinyLabel = "TinyASR"
)

// tinyFiles are the sizes and digests of TinyASR's files.
var tinyFiles = map[string]struct {
	size   int64
	sha256 string
}{
	"silero_vad.onnx.gz":       {1936861, "4f4fd094f7d05a852d037c5c190c91fd2c0b87047f4f788da63ad7322e7fbc13"},
	"tinylid.bin.gz":           {3877996, "40237963d6012b31ac8a62a3efe887f0a1a1a07ed6dd99bf0b3e48b739029876"},
	"en-ru-uk.tzf.gz":          {33400935, "5215d4e6c90b9c119f1267862d83833ba5b6ea9c28c5df4ebefe4265e26f2f53"},
	"zh.tzf.gz":                {37248428, "533cd1ccf30fc6f4e0308dfa81f80f0323bacc51a927c1850a24e7a8e176bb59"},
	"en-es-it-pt.tzf.gz":       {32201841, "7f2dcfcf16abd076769291aff538afa48ae08697c1ec69b90c7b9896f28b2e20"},
	"fr-de.tzf.gz":             {32274593, "bad824503ae2250abab9004e36e863746e540209e01200a2294314e185a6b226"},
	"ja.tzf.gz":                {38764152, "a45ae9ceefd835f445129186d305162ee40a2c7603b2c8bd762e4a51cbb303d7"},
	"ko.tzf.gz":                {37771646, "90628502ceb88b0d06f7d47a0d01f2a2c5be7ff5df940050c8a58837396a24f0"},
	"yue.tzf.gz":               {39728127, "8e7cce5aed5c546930259bb7f0eb5073b72194c2a403775b5b30e00c32fec29e"},
	"ar.tzf.gz":                {31288180, "ab77dcb6a17fd2b4b0d0ecf1534f6b1147ab28dbabcd6e5a4c4340bdd5eeb4e3"},
	"hi-mr-ur.tzf.gz":          {31845582, "e3e961db0dfb0fc7508b70015280a1e7aae97d5a458840ca08b7d475e59a94ed"},
	"bn.tzf.gz":                {35834382, "acf676cdf33b97072f83224a5af7af105f1a4d86d7e448b6a4afc5d387cba791"},
	"id-ms.tzf.gz":             {31307736, "5f4dc3a9a59b4ffbac3dfcef3cbd487c1859cb3967f38c1400e7a85230ae7eac"},
	"vi.tzf.gz":                {36794068, "57435cb0ccc03aabd571b15fe550dcb5474f7abc75d4e7f541aaa7d5cf6d25fe"},
	"th-lo.tzf.gz":             {36804870, "0293cfe94a3a344c308365e348570427d6436f7bcc737da961d69eedc4c2b7d8"},
	"tr-az.tzf.gz":             {31313496, "8c24de3262e4615cb0734a32be7ebf9e48eaddf60d9a9bfd4f95d16bb0691a78"},
	"fa.tzf.gz":                {35815690, "88dce8f9af55e337f325834222808017fe5764a35e5a8ac52375b4779808e71f"},
	"pl-cs-sk.tzf.gz":          {31813763, "66ecf9a7b787e9dc77e8b1eb56357e38f309101ea8c531825b34961f8da891fd"},
	"nl-sv-no-da-is-af.tzf.gz": {38278216, "f3953e13b986071c11fc333ae6d9ca973fc0a67e9364fb5203e4ac7082e8d234"},
	"hu-fi-et.tzf.gz":          {37774766, "1a9748a89206e1dd0d34111d36e9c26e6ce81118da9258287601adcaaebca353"},
	"el.tzf.gz":                {35845004, "d3f8672c1908d2bcc34c92ee33b32ea89deea0c0e94559b923d5b4a7f3cc2361"},
	"he.tzf.gz":                {37799563, "dcda824d137c690816796803af6dfccaab82beb3a1d9387e446803b12aa2d365"},
	"ro-sq.tzf.gz":             {36809390, "3ded1e7a2330cf38ebabbf1521d90f91ab6f3c32fbf01be009910fc190546d91"},
	"bg-sr-hr-bs-sl-mk.tzf.gz": {36792910, "5a0818f88129b4ca15a6e5684901329a056661d9b8b8025d69ac8bb242d9d189"},
	"be.tzf.gz":                {36771925, "550c75a2e67f7d9a8f9a294a30d174ea3d4e6823035ce7905581f034c406f744"},
	"lt-lv.tzf.gz":             {36807639, "908d833e27a77289c20ff114b9567e45836d33eb7b79af037df649906b7d6991"},
	"ka-hy.tzf.gz":             {36813389, "28977ea8f4dae34968e1bc8f717dc8c34773fdbad97e5991c4fa369e22e5d73b"},
	"kk-ky.tzf.gz":             {37766858, "9af0bc3bb49824d7c5e02a9f81118b19d5d8984af75479a8ab18e8e0ccc7bd12"},
	"uz.tzf.gz":                {34192838, "28593eb4d94907077162a508c3953913e25ee1ae7e1c49888812e86e4a955546"},
	"tt-ba.tzf.gz":             {37754681, "3417ec872ce7cd9fff0935534a01d788d05b66d5c3e1b6c84f2b46d020442052"},
	"tk.tzf.gz":                {36778359, "17c8a03f92f6a80f3d20536fea81b685b8fe801f7b2226c767cf0f27fb27c967"},
	"tg.tzf.gz":                {36742394, "362f72d70df36b7c7dfeb78b440165d2c3035468dcb39eed0997aa371ebe2f69"},
	"mn.tzf.gz":                {36715471, "4ad0c074a4996f2e7de27a96504b5967fb53dc218b1c701c7c7b34d87f50f295"},
	"ta-te-kn-ml.tzf.gz":       {38749394, "650a602c38c3472f0edc7aed79419fa059dc1b8887dc2e49e2333503add04853"},
	"gu-bn-pa-si-or-as.tzf.gz": {38290793, "5199fb8981ed019731d7baa1b078043607814b9c10ee76f0ef741a4583d9c83d"},
	"my.tzf.gz":                {35838550, "d0deec7b8c745e5f66424c3b98e745d300b0c5f881372a040216dfcbdffda7ce"},
	"en-km.tzf.gz":             {30127841, "3c967ecf85208ef859f8610084df306b844f01a82f072aeda1413f960774d590"},
	"ku.tzf.gz":                {36787158, "142e1985f19571e75761fecd7d40d27d67f6c21090e4245cdebbb28205b08ae8"},
	"am.tzf.gz":                {36730123, "51a75b6df8bdc1b1d220015c5a9849499dfe63b8e1c59b7e9d4fa5777f6bb827"},
}

func tinyPart(file string) part {
	f := tinyFiles[file]
	return part{tinyDir + "/" + file, hf("TelegramMessenger/TinyASR", "0b8ad96c026b90e3d47e20fa2b3d7b0c87a68239", "models/"+file, f.size, f.sha256)}
}

// tinyShared are the files every pack needs.
var tinyShared = []part{tinyPart(engine.TinyVAD), tinyPart(engine.TinyLID)}

func packsShare(f part) bool {
	return slices.ContainsFunc(tinyShared, func(x part) bool { return x.Name == f.Name })
}

// packOffers are TinyASR's packs, each to download alone.
var packOffers = func() []offer {
	out := make([]offer, len(engine.Packs))
	for i, p := range engine.Packs {
		names := make([]string, len(p.Languages))
		for i, l := range p.Languages {
			names[i] = languageName(l)
		}
		f := tinyPart(p.File)
		out[i] = offer{Name: f.Name, Label: strings.Join(names, " · "), Files: []part{f}, Shared: tinyShared, Languages: p.Languages}
	}
	return out
}()

// tinyLanguages are all that TinyASR hears.
var tinyLanguages = func() []string {
	var out []string
	for _, p := range engine.Packs {
		out = with(out, p.Languages)
	}
	return out
}()

// with adds the languages of more that some lacks.
func with(some, more []string) []string {
	some = slices.Clone(some)
	for _, l := range more {
		if !slices.Contains(some, l) {
			some = append(some, l)
		}
	}
	return some
}

// tinyOffer is TinyASR with the packs for languages, English when it hears
// none of them.
func tinyOffer(languages []string) offer {
	o := offer{Name: tinyDir, Label: tinyLabel, Note: locales.ModelNoteTiny, Files: slices.Clone(tinyShared)}
	add := func(l string) {
		if slices.Contains(o.Languages, l) {
			return
		}
		for _, p := range packOffers {
			if slices.Contains(p.Languages, l) {
				o.Files = append(o.Files, p.Files...)
				o.Languages = with(o.Languages, p.Languages)
				return
			}
		}
	}
	for _, l := range languages {
		// Another's pack may have it.
		if l != "en" {
			add(l)
		}
	}
	if slices.Contains(languages, "en") || len(o.Languages) == 0 {
		add("en")
	}
	return o
}

// listPacks returns the packs in the folder dir, between spaces, or "" when
// it lacks what they need.
func listPacks(dir string) string {
	here := func(file string) bool {
		st, err := os.Stat(filepath.Join(dir, file))
		return err == nil && !st.IsDir()
	}
	if !here(engine.TinyVAD) || !here(engine.TinyLID) {
		return ""
	}
	var out []string
	for _, p := range engine.Packs {
		if here(p.File) {
			out = append(out, p.File)
		}
	}
	return strings.Join(out, " ")
}

// tinyFetching returns the first of TinyASR's downloads that runs, the
// offer's before those of single packs.
func (a *App) tinyFetching() *fetch {
	if f := a.fetches[tinyDir]; f.active.Get() {
		return f
	}
	for _, o := range packOffers {
		if f := a.fetches[o.Name]; f.active.Get() {
			return f
		}
	}
	return nil
}

// deletePack removes a pack, and with the last one the files they share,
// which a download that runs needs.
func (a *App) deletePack(name string) {
	dir := filepath.Join(a.modelsDir(), tinyDir)
	files := []string{path.Base(name)}
	last := listPacks(dir) == files[0] && ui.Untrack(a.tinyFetching) == nil
	if last {
		files = append(files, engine.TinyVAD, engine.TinyLID)
	}
	a.unload(dir)
	for _, f := range files {
		a.removeFile(filepath.Join(dir, f))
	}
	if last {
		os.Remove(dir) // unless something else is in it
	}
	a.refreshModels()
}

// languageNames are those the system's data lacks.
var languageNames = map[string]string{"ckb": "کوردیی ناوەندی", "ku": "kurdî", "tg": "тоҷикӣ", "tt": "татар"}

// languageName is what speakers of the language of a code call it.
func languageName(code string) string {
	if n := i18n.Autonym(code); n != "" {
		return n
	}
	if n := languageNames[code]; n != "" {
		return n
	}
	return code
}

// packsHere are the packs in the models folder.
func (a *App) packsHere() []offer {
	models := a.models.Get()
	var out []offer
	for _, p := range packOffers {
		if p.in(models) {
			out = append(out, p)
		}
	}
	return out
}

// tinyRow is TinyASR among the models: the languages it has, and the
// dialog that adds and deletes them.
func (a *App) tinyRow() {
	ui.Dialog(a.packing, func(panel ui.Element) {
		panel.Style(s.Width(480))
		a.packList()
	})
	ui.Row().Style(titleRow, s.Padding(12, 16), kit.RowMotion).Children(func() {
		ui.Column().Style(rowText).Children(func() {
			ui.Text(tinyLabel)
			kit.Muted(func() string {
				if f := a.tinyFetching(); f != nil {
					return locales.ModelDownloading(f.progress.Get())
				}
				var names []string
				for _, p := range a.packsHere() {
					names = append(names, p.Label)
				}
				if len(names) > 0 {
					return strings.Join(names, " · ")
				}
				return locales.ModelNoteTiny()
			})
			ui.Show(func() bool { return a.tinyError() != "" }, func() {
				ui.Text(func() string { return locales.ModelFailed(a.tinyError()) }).Style(s.FontSize(12), danger).Selectable()
			})
		})
		// The packs have their own in the dialog.
		all := a.fetches[tinyDir]
		ui.Show(all.active.Get, func() {
			ui.Button(locales.ActionCancelDownload()).Key("cancel-packs").OnClick(func() { a.cancelDownload(offer{Name: tinyDir}) })
		})
		ui.Button(locales.PacksChoose()).Key("packs").OnClick(func() { a.packing.Set(true) })
	})
}

// tinyError is why the last download of a pack that is not there failed.
func (a *App) tinyError() string {
	if e := a.fetches[tinyDir].err.Get(); e != "" {
		return e
	}
	models := a.models.Get()
	for _, o := range packOffers {
		if e := a.fetches[o.Name].err.Get(); e != "" && !o.in(models) {
			return e
		}
	}
	return ""
}

// packList offers the packs, those of the user's languages first.
func (a *App) packList() {
	speaks, size := ui.Untrack(a.speaks), ui.Current().Size()
	list := slices.Clone(packOffers)
	first := func(o offer) int {
		if slices.ContainsFunc(tinyOffer(speaks).Files, func(f part) bool { return f.Name == o.Name }) {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(list, func(x, y offer) int { return first(x) - first(y) })
	ui.Column().Style(s.Gap(14)).Children(func() {
		ui.Text(locales.PacksTitle()).Style(s.FontWeight(600))
		// The title and the button stay in a small window.
		ui.ScrollView().Style(s.MaxHeight(func() float32 { return min(420, size.Get().Height-170) })).Children(func() {
			ui.Column().Dividers(s.Rule{Width: 1, Color: s.Palette.Border}).Children(func() { a.offerRows(list) })
		})
		ui.Row().Style(s.Justify(s.End)).Children(func() {
			ui.PrimaryButton(locales.PacksDone()).Key("packs-done").OnClick(func() { a.packing.Set(false) })
		})
	})
}

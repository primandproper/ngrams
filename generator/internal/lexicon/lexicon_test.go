package lexicon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shoenig/test/must"
)

// spanishAff carries every voseo and vosotros rule the loader drops, which it requires.
const spanishAff = `SFX ô Y 2
SFX ô r te [aei]r
SFX ô ir íos ir
SFX X Y 5
SFX X er é er
SFX X ir í ir
SFX X ir íais ir
SFX X r ais ír
SFX X r s ír
SFX S Y 1
SFX S 0 es n
SFX J Y 1
SFX J er en er
`

// writeFiles writes name → contents under dir, creating parent directories.
func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()

	for name, contents := range files {
		path := filepath.Join(dir, name)
		must.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		must.NoError(t, os.WriteFile(path, []byte(contents), 0o600))
	}
}

func TestFold(T *testing.T) {
	T.Parallel()

	T.Run("lowercases and strips accents", func(t *testing.T) {
		t.Parallel()

		word, ok := Fold("Canción")
		must.True(t, ok)
		must.Eq(t, "cancion", word)
	})

	T.Run("keeps ñ", func(t *testing.T) {
		t.Parallel()

		word, ok := Fold("Niño")
		must.True(t, ok)
		must.Eq(t, "niño", word)
	})

	T.Run("rejects anything outside a-z and ñ", func(t *testing.T) {
		t.Parallel()

		for _, word := range []string{"don't", "co-op", "r2d2", "naïve", ""} {
			_, ok := Fold(word)
			must.False(t, ok, must.Sprintf("folding %q", word))
		}
	})
}

func TestLexicon_Lookup(T *testing.T) {
	T.Parallel()

	lex := New(map[string]string{"cat": "cat", "cats": "cats", "dog": "dog"}, nil, nil, nil, nil, nil)

	T.Run("finds a word that is also a prefix", func(t *testing.T) {
		t.Parallel()

		isWord, isPrefix := lex.Lookup("cat")
		must.True(t, isWord)
		must.True(t, isPrefix)
	})

	T.Run("finds a prefix that isn't a word", func(t *testing.T) {
		t.Parallel()

		isWord, isPrefix := lex.Lookup("ca")
		must.False(t, isWord)
		must.True(t, isPrefix)
	})

	T.Run("finds neither past the last word", func(t *testing.T) {
		t.Parallel()

		isWord, isPrefix := lex.Lookup("zebra")
		must.False(t, isWord)
		must.False(t, isPrefix)
	})

	T.Run("finds neither between words", func(t *testing.T) {
		t.Parallel()

		isWord, isPrefix := lex.Lookup("cb")
		must.False(t, isWord)
		must.False(t, isPrefix)
	})
}

func TestLoad(T *testing.T) {
	T.Parallel()

	T.Run("loads english", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{
			"raw/en/enable1.txt":          "cat\ncats\nkerb\ndog\ngrue\nhwan\nshit\n",
			"raw/en/en_full.txt":          "cat 100\ngrue 70\nhwan 60\nkerb 55\nshit 50\ndog 5\nzzz 1\n",
			"blocklists/en.txt":           "# comment\ngrue\n\n",
			"blocklists/en-profanity.txt": "# comment\nshit\n",
			"blocklists/other.txt":        "",
			"exclusions/en.txt":           "# comment\nhwan\n",
			"removals/en.txt":             "# comment\nkerb\n",
		})

		lex, err := Load("en", &Config{
			DataDir:      filepath.Join(dir, "raw"),
			BlocklistDir: filepath.Join(dir, "blocklists"),
			ExclusionDir: filepath.Join(dir, "exclusions"),
			RemovalDir:   filepath.Join(dir, "removals"),
			MinCount:     20,
		})
		must.NoError(t, err)

		must.Eq(t, 6, lex.Size())
		must.Eq(t, []string{"cat", "dog"}, lex.Targets())
		must.True(t, lex.Blocked("shit"))
		must.True(t, lex.Profane("shit"))
		must.True(t, lex.Blocked("grue"))
		must.False(t, lex.Profane("grue"), must.Sprint("a word blocked for everyone can't be turned on"))

		count, common := lex.Count("cat")
		must.True(t, common)
		must.Eq(t, 100, count)

		isWord, _ := lex.Lookup("hwan")
		must.True(t, isWord, must.Sprint("an excluded word is still a word"))
		must.False(t, lex.Blocked("hwan"))
		_, common = lex.Count("hwan")
		must.True(t, common)

		_, common = lex.Count("dog")
		must.False(t, common)

		isWord, _ = lex.Lookup("kerb")
		must.False(t, isWord, must.Sprint("a removed word isn't a word"))
		_, common = lex.Count("kerb")
		must.False(t, common)
	})

	T.Run("drops english plurals and past tenses from answers", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		words := "bake\nbaked\nbos\nboss\ncat\ncats\nfree\nfreed\nbed\n"
		writeFiles(t, dir, map[string]string{
			"raw/en/enable1.txt": words,
			"raw/en/en_full.txt": strings.ReplaceAll(words, "\n", " 100\n"),
			"blocklists/en.txt":  "",
			"exclusions/en.txt":  "",
			"removals/en.txt":    "",

			"blocklists/en-profanity.txt": "",
		})

		lex, err := Load("en", &Config{
			DataDir:      filepath.Join(dir, "raw"),
			BlocklistDir: filepath.Join(dir, "blocklists"),
			ExclusionDir: filepath.Join(dir, "exclusions"),
			RemovalDir:   filepath.Join(dir, "removals"),
			MinCount:     20,
		})
		must.NoError(t, err)

		must.Eq(t, []string{"bake", "bed", "bos", "boss", "cat", "free"}, lex.Answers())
		must.SliceLen(t, 9, lex.Targets())
	})

	T.Run("drops english -es, -ies, -ied, and doubled -ed inflections from answers", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		words := "buzz\nbuzzes\ncopied\ncopy\ncopies\nglass\nglasses\nhero\nheroes\nseries\nspeed\ntax\ntaxes\ntip\ntipped\nwash\nwashes\n"
		writeFiles(t, dir, map[string]string{
			"raw/en/enable1.txt": words,
			"raw/en/en_full.txt": strings.ReplaceAll(words, "\n", " 100\n"),
			"blocklists/en.txt":  "",
			"exclusions/en.txt":  "",
			"removals/en.txt":    "",

			"blocklists/en-profanity.txt": "",
		})

		lex, err := Load("en", &Config{
			DataDir:      filepath.Join(dir, "raw"),
			BlocklistDir: filepath.Join(dir, "blocklists"),
			ExclusionDir: filepath.Join(dir, "exclusions"),
			RemovalDir:   filepath.Join(dir, "removals"),
			MinCount:     20,
		})
		must.NoError(t, err)

		must.Eq(t, []string{"buzz", "copy", "glass", "hero", "series", "speed", "tax", "tip", "wash"}, lex.Answers())
		must.SliceLen(t, 17, lex.Targets())
	})

	T.Run("loads spanish, dropping voseo and vosotros", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{
			"raw/es/es_MX.aff":   spanishAff,
			"raw/es/es_MX.dic":   "7\ncanción/S\njoder/J\nvivir/X\ndad\nMéxico\nguzmán/S\nfútbol\n",
			"raw/es/es_full.txt": "canción 300\ncancion 10\njoder 200\ndad 90\ncanciones 50\nméxico 80\nguzmán 70\n",
			"blocklists/es.txt":  "",
			"exclusions/es.txt":  "guzmán\n",
			"removals/es.txt":    "fútbol\n",

			"blocklists/es-profanity.txt": "joder\n",
		})

		lex, err := Load("es", &Config{
			DataDir:      filepath.Join(dir, "raw"),
			BlocklistDir: filepath.Join(dir, "blocklists"),
			ExclusionDir: filepath.Join(dir, "exclusions"),
			RemovalDir:   filepath.Join(dir, "removals"),
			MinCount:     20,
		})
		must.NoError(t, err)

		must.Eq(t, []string{"cancion"}, lex.Targets())
		must.Eq(t, []string{"cancion"}, lex.Answers())
		must.Eq(t, "canción", lex.Display("cancion"))

		count, common := lex.Count("cancion")
		must.True(t, common)
		must.Eq(t, 310, count)

		must.True(t, lex.Blocked("joden"), must.Sprint("forms of a blocked stem are blocked"))
		must.True(t, lex.Profane("joden"), must.Sprint("forms of a profane stem can be turned on"))

		isWord, _ := lex.Lookup("vivi")
		must.False(t, isWord, must.Sprint("voseo rule dropped"))
		isWord, _ = lex.Lookup("dad")
		must.False(t, isWord, must.Sprint("vosotros stem dropped"))
		isWord, _ = lex.Lookup("mexico")
		must.False(t, isWord, must.Sprint("capitalized stem dropped"))
		isWord, _ = lex.Lookup("guzman")
		must.True(t, isWord, must.Sprint("an excluded stem is still a word"))
		isWord, _ = lex.Lookup("futbol")
		must.False(t, isWord, must.Sprint("a removed word isn't a word"))
	})

	T.Run("keeps a form blocked for everyone when a profane stem shares it", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{
			"raw/es/es_MX.aff":   spanishAff,
			"raw/es/es_MX.dic":   "2\ncomer/J\ncomen\n",
			"raw/es/es_full.txt": "comer 300\ncomen 200\n",
			"blocklists/es.txt":  "comen\n",
			"exclusions/es.txt":  "",
			"removals/es.txt":    "",

			"blocklists/es-profanity.txt": "comer\n",
		})

		lex, err := Load("es", &Config{
			DataDir:      filepath.Join(dir, "raw"),
			BlocklistDir: filepath.Join(dir, "blocklists"),
			ExclusionDir: filepath.Join(dir, "exclusions"),
			RemovalDir:   filepath.Join(dir, "removals"),
			MinCount:     20,
		})
		must.NoError(t, err)

		must.True(t, lex.Profane("comer"))
		must.True(t, lex.Blocked("comen"))
		must.False(t, lex.Profane("comen"))
	})

	T.Run("keeps flagless spanish stems out of answers", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{
			"raw/es/es_MX.aff":   spanishAff,
			"raw/es/es_MX.dic":   "2\nvera/S\nseré\n",
			"raw/es/es_full.txt": "verá 500\nvera 10\nseré 300\n",
			"blocklists/es.txt":  "",
			"exclusions/es.txt":  "",
			"removals/es.txt":    "",

			"blocklists/es-profanity.txt": "",
		})

		lex, err := Load("es", &Config{
			DataDir:      filepath.Join(dir, "raw"),
			BlocklistDir: filepath.Join(dir, "blocklists"),
			ExclusionDir: filepath.Join(dir, "exclusions"),
			RemovalDir:   filepath.Join(dir, "removals"),
			MinCount:     20,
		})
		must.NoError(t, err)

		must.Eq(t, []string{"sere", "vera"}, lex.Targets())
		must.Eq(t, []string{"vera"}, lex.Answers())
		must.Eq(t, "vera", lex.Display("vera"), must.Sprint("the stem's spelling beats its homograph"))
		must.Eq(t, "seré", lex.Display("sere"))
	})

	T.Run("keeps only real two-letter spanish words", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{
			"raw/es/es_MX.aff":   spanishAff,
			"raw/es/es_MX.dic":   "3\ncl\nel\nño\n",
			"raw/es/es_full.txt": "el 900\ncl 175\nño 100\n",
			"blocklists/es.txt":  "",
			"exclusions/es.txt":  "",
			"removals/es.txt":    "",

			"blocklists/es-profanity.txt": "",
		})

		lex, err := Load("es", &Config{
			DataDir:      filepath.Join(dir, "raw"),
			BlocklistDir: filepath.Join(dir, "blocklists"),
			ExclusionDir: filepath.Join(dir, "exclusions"),
			RemovalDir:   filepath.Join(dir, "removals"),
			MinCount:     20,
		})
		must.NoError(t, err)

		must.Eq(t, []string{"el", "ño"}, lex.Targets())
		isWord, _ := lex.Lookup("cl")
		must.False(t, isWord, must.Sprint("abbreviation dropped"))
	})

	T.Run("rejects an unsupported language", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{"blocklists/fr.txt": ""})

		_, err := Load("fr", &Config{DataDir: dir, BlocklistDir: filepath.Join(dir, "blocklists")})
		must.Error(t, err)
	})

	T.Run("rejects a blocklist entry that isn't a plain word", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{"blocklists/en.txt": "co-op\n"})

		_, err := Load("en", &Config{DataDir: dir, BlocklistDir: filepath.Join(dir, "blocklists")})
		must.Error(t, err)
	})

	T.Run("fails on a missing exclusion list", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{
			"raw/en/enable1.txt": "cat\n",
			"raw/en/en_full.txt": "cat 100\n",
			"blocklists/en.txt":  "",

			"blocklists/en-profanity.txt": "",
		})

		_, err := Load("en", &Config{
			DataDir:      filepath.Join(dir, "raw"),
			BlocklistDir: filepath.Join(dir, "blocklists"),
			ExclusionDir: filepath.Join(dir, "exclusions"),
			RemovalDir:   filepath.Join(dir, "removals"),
			MinCount:     20,
		})
		must.Error(t, err)
	})

	T.Run("fails on a missing dictionary", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{
			"blocklists/en.txt": "", "blocklists/en-profanity.txt": "", "exclusions/en.txt": "", "removals/en.txt": "",
		})

		_, err := Load("en", &Config{
			DataDir: dir, BlocklistDir: filepath.Join(dir, "blocklists"), ExclusionDir: filepath.Join(dir, "exclusions"),
			RemovalDir: filepath.Join(dir, "removals"),
		})
		must.Error(t, err)
	})
}

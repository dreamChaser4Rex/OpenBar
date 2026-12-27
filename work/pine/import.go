package pine

import (
	"regexp"
	"strings"

	"candle/lang"
)

type libraryImport struct {
	path  string
	alias string
	t     token
	used  bool
}

var libraryImportRE = regexp.MustCompile(`^import\s+([A-Za-z0-9_./-]+)\s+as\s+([A-Za-z_][A-Za-z_0-9]*)(?:\s*//.*)?$`)

func prepareImports(src string) (string, []libraryImport, error) {
	var out strings.Builder
	var imports []libraryImport
	aliases := map[string]bool{}
	for offset, rest := 0, src; len(rest) > 0; {
		n := strings.IndexByte(rest, '\n')
		if n < 0 {
			n = len(rest)
		} else {
			n++
		}
		line := rest[:n]
		rest = rest[n:]
		content := strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		trimmed := strings.TrimLeft(content, " \t")
		if !strings.HasPrefix(trimmed, "import") || len(trimmed) > len("import") && !strings.ContainsRune(" \t", rune(trimmed[len("import")])) {
			out.WriteString(line)
			offset += len(line)
			continue
		}
		start := offset + len(content) - len(trimmed)
		match := libraryImportRE.FindStringSubmatch(trimmed)
		if match == nil {
			return "", nil, &Error{Start: start, End: start + len("import"), Msg: lang.T("OpenBar 不支持 import 别的库")}
		}
		path, alias := match[1], match[2]
		if path != "boitoki/AwesomeColor/4" && path != "n00btraders/Timezone/1" {
			return "", nil, &Error{Start: start, End: start + len("import"), Msg: lang.T("OpenBar 不支持 import 别的库")}
		}
		if aliases[alias] {
			return "", nil, &Error{Start: start, End: start + len("import"), Msg: lang.F("库别名 %s 已经导入过", alias)}
		}
		aliases[alias] = true
		newline := line[len(content):]
		out.WriteString(strings.Repeat(" ", len(content)))
		out.WriteString(newline)
		imports = append(imports, libraryImport{path: path, alias: alias, t: token{kind: tkIdent, text: "import", start: start, end: start + len("import")}})
		offset += len(line)
	}
	prepared := out.String()
	for i := range imports {
		used := regexp.MustCompile(`\b` + regexp.QuoteMeta(imports[i].alias) + `\s*\.`)
		imports[i].used = used.MatchString(prepared)
	}
	return prepared, imports, nil
}

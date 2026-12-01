package propose

import (
	"writer/editor"
	"writer/workspace"
)

func storedMarks(rs []editor.Range) []workspace.ChapterMark {
	var out []workspace.ChapterMark
	for _, r := range rs {
		out = append(out, workspace.ChapterMark{
			Kind: r.Kind, Start: r.Start, End: r.End, Note: r.Tag,
			Orphaned: r.Orphaned, Quote: r.Quote,
			ID: r.Meta["key"], Of: r.Meta["ref"], At: r.Meta["at"], Dropped: r.Meta["dropped"] == "1",
		})
	}
	return out
}

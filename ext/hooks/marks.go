package hooks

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

func liveMarks(d *editor.Doc) []workspace.ChapterMark {
	ms := storedMarks(d.Ranges())
	for i := range ms {
		if !ms[i].Orphaned {
			ms[i].Quote = d.Slice(ms[i].Start, ms[i].End)
		}
	}
	return ms
}

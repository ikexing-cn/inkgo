package desk

import (
	"errors"
	"fmt"
	"strings"

	"writer/locales"
	"writer/modules"
	"writer/shelf"
	"writer/workspace"
)

// ErrorTranslator formats a known error, using reason for its nested causes.
type ErrorTranslator = func(err error, reason func(error) string) (string, bool)

// setupFailure is shared by AI configuration errors without importing their packages.
type setupFailure interface {
	error
	Setup()
}

func (a *App) errText(err error) string {
	if err == nil {
		return ""
	}
	switch cause := err.(type) {
	case *workspace.LanguageError:
		return locales.BookLanguageUnsupported(cause.Value)
	case workspace.Error:
		switch cause {
		case workspace.ErrTitleEmpty:
			return locales.WorkspaceTitleEmpty()
		case workspace.ErrMoveIntoSelf:
			return locales.WorkspaceMoveIntoSelf()
		case workspace.ErrCheckChanged:
			return locales.WorkspaceCheckChanged()
		case workspace.ErrSettingChanged:
			return locales.WorkspaceSettingChanged()
		case workspace.ErrLegacySchema:
			return locales.WorkspaceLegacySchema()
		case workspace.ErrChangedOutside:
			return locales.WorkspaceChangedOutside()
		}
	case *workspace.TrashMissingError:
		return locales.WorkspaceTrashMissing(fmt.Sprintf("%q", cause.ID))
	case *shelf.NoBookError:
		return locales.ShelfNoBook(cause.Path)
	case *modules.SetupError:
		return a.errText(cause.Err)
	case openBookError:
		return locales.AppOpenBookFailed(cause.book, a.errText(cause.err))
	case moduleFailedError:
		return locales.ExtFailed(cause.name(), a.errText(cause.err))
	}
	if a.modules != nil {
		for _, tr := range a.modViews.errTx {
			var text string
			var ok bool
			if a.modules.Guard(tr.owner, "translate_error", func() { text, ok = tr.value.TranslateError(err, a.errText) }) == nil && ok {
				return text
			}
		}
	}
	for _, translate := range a.ErrorText {
		if text, ok := translate(err, a.errText); ok {
			return text
		}
	}
	if inner := errors.Unwrap(err); inner != nil {
		return strings.Replace(err.Error(), inner.Error(), a.errText(inner), 1)
	}
	return err.Error()
}

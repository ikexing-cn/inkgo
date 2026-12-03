package engine

import (
	"errors"
	"fmt"
)

var ErrChapterGone = errors.New("discussion: chat chapter no longer exists")
var ErrNoModelReason = errors.New("discussion: chat model not configured")
var ErrInputRequired = errors.New("discussion: chat input required")
var ErrNewChatRequired = errors.New("discussion: draft and rewrite require a new chat")
var ErrAlreadyReplied = errors.New("discussion: message already has a reply")
var ErrRetryMissing = errors.New("discussion: message to retry not found")
var ErrEmptyReply = errors.New("discussion: empty reply; original saved")
var ErrSelectionInvalid = errors.New("discussion: invalid source selection")
var ErrSelectionBlank = errors.New("discussion: selection contains only whitespace")
var ErrSourceMissing = errors.New("discussion: source message not found")
var ErrEmptyDigest = errors.New("discussion: empty summary")

type CompactError struct{ Err error }

func (e *CompactError) Error() string {
	return fmt.Sprintf("discussion: cannot compact chat; original saved: %v", e.Err)
}

func (e *CompactError) Unwrap() error { return e.Err }

type ReplyError struct{ Err error }

func (e *ReplyError) Error() string {
	return fmt.Sprintf("discussion: chat failed; original saved: %v", e.Err)
}

func (e *ReplyError) Unwrap() error { return e.Err }

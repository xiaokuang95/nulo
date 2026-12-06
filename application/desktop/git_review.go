package main

import (
	"crypto/sha256"
	"fmt"
	"strings"
)

type savedFileReview struct {
	Path     string          `json:"path"`
	Key      string          `json:"key"`
	Reviewed bool            `json:"reviewed,omitempty"`
	Note     string          `json:"note,omitempty"`
	Comments []reviewComment `json:"comments,omitempty"`
}

type savedChangeReview struct {
	CWD   string            `json:"cwd"`
	Files []savedFileReview `json:"files"`
}

func changeReviewKey(file changeFile) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(file.Status+"\n"+strings.Join(file.Diff, "\n"))))
}

func captureChangeReview(s *session) *savedChangeReview {
	if s.Changes == nil || s.Changes.CWD != s.CWD {
		return nil
	}
	saved := &savedChangeReview{CWD: s.CWD}
	for _, file := range s.Changes.Files {
		if !file.Reviewed && file.Note == "" && len(file.Comments) == 0 {
			continue
		}
		key := file.reviewKey
		if key == "" && file.DiffError == "" {
			key = changeReviewKey(file)
		}
		saved.Files = append(saved.Files, savedFileReview{
			Path: file.Path, Key: key, Reviewed: file.Reviewed, Note: file.Note,
			Comments: append([]reviewComment(nil), file.Comments...),
		})
	}
	if len(saved.Files) == 0 {
		return nil
	}
	return saved
}

func restoreChangeReview(s *session, saved *savedChangeReview) {
	if saved == nil || saved.CWD != s.CWD {
		return
	}
	// Only a matching fresh Git diff can restore line notes and reviewed status.
	s.Changes = &changeSet{CWD: saved.CWD}
	for _, file := range saved.Files {
		s.Changes.Files = append(s.Changes.Files, changeFile{
			Path: file.Path, reviewKey: file.Key, Reviewed: file.Reviewed, Note: file.Note,
			Comments: append([]reviewComment(nil), file.Comments...),
		})
	}
}

package referencebatches

import (
	"app/actions"
	"app/handlers/admin"
	"app/models"
	"errors"
	"io"
	"strings"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/web"
)

const previewKey = "direct_reference_batch_preview"

type preview struct {
	IDs        []int64 `json:"ids"`
	Digest     string  `json:"digest"`
	Permission string  `json:"permission"`
	Expires    int64   `json:"expires"`
	UserID     int64   `json:"user_id"`
	File       bool    `json:"file"`
}

type page struct {
	admin.Page
	Batch   actions.DirectReferenceBatch
	Problem string
	Saved   bool
}

func Create(r *web.Request) *web.Response {
	return render(page{})
}

func Store(r *web.Request) *web.Response {
	r.Session().Forget(previewKey)
	f, err := r.Bind[struct {
		IDs        string      `json:"song_ids"`
		Permission string      `json:"permission"`
		Manifest   *web.Upload `json:"manifest"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	f.Permission = strings.TrimSpace(f.Permission)
	if f.Permission == "" || utf8.RuneCountInString(f.Permission) > 500 {
		return render(page{Problem: "Masukkan catatan izin sumber (maksimum 500 karakter)."}).WithStatus(422)
	}
	ids, err := actions.DirectReferenceIDs(f.IDs)
	if err != nil {
		return held(err)
	}
	source, err := openManifest(f.Manifest)
	if err != nil {
		return web.Fail(err)
	}
	if source != nil {
		defer source.Close()
	}
	batch, err := actions.PreviewDirectReferences(r, ids, source)
	if err != nil {
		return held(err)
	}
	u := models.CurrentUser(r)
	r.Session().Put(previewKey, preview{ids, batch.Digest, f.Permission, date.Now(r).Add(actions.DirectReferencePreviewLifetime).Unix(), u.ID, f.Manifest != nil})
	return render(page{Batch: batch})
}

func Update(r *web.Request) *web.Response {
	f, err := r.Bind[struct {
		Digest   string      `json:"digest"`
		Manifest *web.Upload `json:"manifest"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	p, ok := (r.Session().Value[preview](previewKey))
	u := models.CurrentUser(r)
	if !ok || p.UserID != u.ID || p.Expires <= date.Now(r).Unix() || p.Digest != f.Digest || p.File != (f.Manifest != nil) {
		return render(page{Problem: "Pratinjau tidak cocok atau sudah kedaluwarsa. Buat pratinjau baru."}).WithStatus(409)
	}
	r.Session().Forget(previewKey)
	source, err := openManifest(f.Manifest)
	if err != nil {
		return web.Fail(err)
	}
	if source != nil {
		defer source.Close()
	}
	batch, err := actions.SaveDirectReferences(r, p.IDs, source, p.Digest, p.Permission, p.UserID)
	if err != nil {
		return held(err)
	}
	return render(page{Batch: batch, Saved: true})
}

func openManifest(upload *web.Upload) (io.ReadCloser, error) {
	if upload == nil {
		return nil, nil
	}
	return upload.Open()
}

func held(err error) *web.Response {
	if !errors.Is(err, actions.ErrDirectReferenceBatch) {
		return web.Fail(err)
	}
	return render(page{Problem: strings.TrimPrefix(err.Error(), actions.ErrDirectReferenceBatch.Error()+": ")}).WithStatus(409)
}

func render(data page) *web.Response {
	data.Page = admin.Page{Title: "Impor batch referensi chord — GumChord", Active: "chordreviews"}
	return web.View("admin.referencebatch", data)
}

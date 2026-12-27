package web

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/google/uuid"
)

const (
	photosField      = "photos"
	labelField       = "label"
	maxUploadFiles   = 10
	maxUploadsAtOnce = 3
	maxUploadBytes   = maxUploadFiles*photo.MaxBytes + 1<<20
	uploadTimeout    = 10 * time.Minute
	uploadWait       = uploadTimeout / 2
	fetchHeader      = "X-Requested-With"
	fetchValue       = "fetch"
	photoCacheRule   = "private, max-age=31536000, immutable"
	maxPhotoMB       = photo.MaxBytes >> 20
	maxMegapixels    = photo.MaxPixels / 1_000_000
	photosAnchor     = "#photos"
	photoSavedParam  = "saved"
)

var (
	errTooManyFiles = errors.New("too many files")
	errNoPhotos     = errors.New("no photos")
)

var photoSavedMessages = map[string]string{
	"described": "photos.saved.described",
	"cover":     "photos.saved.cover",
}

type uploadLimits struct {
	MaxFiles int
	MaxMB    int
	MaxBytes int
}

var limits = uploadLimits{MaxFiles: maxUploadFiles, MaxMB: maxPhotoMB, MaxBytes: photo.MaxBytes}

func isFetch(r *http.Request) bool {
	return r.Header.Get(fetchHeader) == fetchValue
}

func extendDeadlines(w http.ResponseWriter) {
	rc := http.NewResponseController(w)
	deadline := time.Now().Add(uploadTimeout)
	_ = rc.SetReadDeadline(deadline)
	_ = rc.SetWriteDeadline(deadline)
}

func (a *server) waitForUploadSlot(w http.ResponseWriter, r *http.Request) (release func(), ok bool) {
	extendDeadlines(w)
	ctx, cancel := context.WithTimeout(r.Context(), uploadWait)
	defer cancel()
	select {
	case a.uploadSlots <- struct{}{}:
		extendDeadlines(w)
		return func() { <-a.uploadSlots }, true
	case <-ctx.Done():
		http.Error(w, "too many uploads", http.StatusServiceUnavailable)
		return nil, false
	}
}

func photoErrorMessage(r *http.Request, err error, fileName string) (string, bool) {
	localizer := localizerFrom(r.Context())
	var message string
	switch {
	case errors.Is(err, photo.ErrTooLarge):
		message = localizer.T("error.photo.too_large", maxPhotoMB)
	case errors.Is(err, photo.ErrTooManyPixels):
		message = localizer.T("error.photo.pixels", maxMegapixels)
	case errors.Is(err, errTooManyFiles):
		return localizer.T("error.photo.too_many", maxUploadFiles), true
	case errors.Is(err, errNoPhotos):
		return localizer.T("error.photo.none"), true
	default:
		found, ok := formErrorMessage(localizer, err)
		if !ok {
			return "", false
		}
		message = found
	}
	if fileName == "" {
		return message, true
	}
	return localizer.T("error.photo.file", fileName, message), true
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

type uploadedFile struct {
	name string
	data []byte
}

func nextUpload(reader *multipart.Reader, field string) (*uploadedFile, error) {
	for {
		part, err := reader.NextPart()
		if err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				return nil, photo.ErrTooLarge
			}
			return nil, err
		}
		if part.FormName() != field || part.FileName() == "" {
			_ = part.Close()
			continue
		}
		data, err := io.ReadAll(io.LimitReader(part, photo.MaxBytes+1))
		_ = part.Close()
		var tooBig *http.MaxBytesError
		switch {
		case errors.As(err, &tooBig), len(data) > photo.MaxBytes:
			return &uploadedFile{name: part.FileName()}, photo.ErrTooLarge
		case err != nil:
			return nil, err
		}
		return &uploadedFile{name: part.FileName(), data: data}, nil
	}
}

func (a *server) uploadTreePhotos(w http.ResponseWriter, r *http.Request) {
	treeID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	release, ok := a.waitForUploadSlot(w, r)
	if !ok {
		return
	}
	defer release()
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	reader, err := r.MultipartReader()
	if err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	u, _ := currentUser(r.Context())
	caseID := optionalID(r.URL.Query().Get("case"))
	count := 0
	for {
		file, err := nextUpload(reader, photosField)
		if errors.Is(err, io.EOF) {
			break
		}
		name := ""
		if file != nil {
			name = file.name
		}
		if err == nil && count == maxUploadFiles {
			err = errTooManyFiles
		}
		if err == nil {
			_, err = a.opts.Commands.Handle(r.Context(), app.UploadTreePhotoCmd{ID: uuid.New(), OwnerID: u.ID, TreeID: treeID, CaseID: caseID, Data: file.data, At: time.Now()})
		}
		if err != nil {
			a.treeUploadError(w, r, treeID, name, err)
			return
		}
		count++
	}
	if count == 0 {
		a.treeUploadError(w, r, treeID, "", errNoPhotos)
		return
	}
	if isFetch(r) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if caseID != uuid.Nil {
		http.Redirect(w, r, casePath(caseID)+"?saved=photos"+photosAnchor, http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, treesPath+"/"+treeID.String()+"?saved=photos"+photosAnchor, http.StatusSeeOther)
}

func (a *server) treeUploadError(w http.ResponseWriter, r *http.Request, treeID uuid.UUID, fileName string, err error) {
	if errors.Is(err, tree.ErrNotFound) || errors.Is(err, health.ErrCaseNotFound) {
		if isFetch(r) {
			writeJSONError(w, http.StatusNotFound, localizerFrom(r.Context()).T("error.not_found.title"))
			return
		}
		a.notFound(w, r)
		return
	}
	message, ok := photoErrorMessage(r, err, fileName)
	if !ok {
		a.opts.Log.ErrorContext(r.Context(), "Error uploading photo", "path", r.URL.Path, "err", err)
		if isFetch(r) {
			writeJSONError(w, http.StatusInternalServerError, localizerFrom(r.Context()).T("error.unexpected.title"))
			return
		}
		a.render(w, r, http.StatusInternalServerError, &view{Template: "error.html", TitleKey: "error.unexpected.title"})
		return
	}
	if isFetch(r) {
		writeJSONError(w, http.StatusUnprocessableEntity, message)
		return
	}
	r.SetPathValue("id", treeID.String())
	v, found := a.findTree(w, r)
	if !found {
		return
	}
	a.renderTreePage(w, r, http.StatusUnprocessableEntity, &v, &treeDetailData{Error: message})
}

func (a *server) listTreePhotos(w http.ResponseWriter, r *http.Request, treeID uuid.UUID) ([]app.PhotoView, bool) {
	u, _ := currentUser(r.Context())
	result, err := a.opts.Queries.Handle(r.Context(), app.ListTreePhotosQuery{TreeID: treeID, OwnerID: u.ID})
	switch {
	case errors.Is(err, tree.ErrNotFound):
		a.notFound(w, r)
		return nil, false
	case err != nil:
		a.fail(w, r, "Error listing photos", err)
		return nil, false
	}
	views, ok := result.([]app.PhotoView)
	if !ok {
		a.fail(w, r, "Error listing photos", errUnexpectedResult)
		return nil, false
	}
	return views, true
}

type photoYear struct {
	Year   string
	Photos []photoCard
}

type photoCard struct {
	app.PhotoView
	Date string
}

func (c *photoCard) InCase() bool { return c.CaseID != uuid.Nil }

func photoCards(locale string, views []app.PhotoView) []photoCard {
	cards := make([]photoCard, 0, len(views))
	for i := range views {
		cards = append(cards, photoCard{PhotoView: views[i], Date: formatDate(locale, views[i].TakenOn)})
	}
	return cards
}

func groupPhotos(cards []photoCard) []photoYear {
	var years []photoYear
	for i := range cards {
		year := yearOf(cards[i].TakenOn)
		if len(years) == 0 || years[len(years)-1].Year != year {
			years = append(years, photoYear{Year: year})
		}
		last := &years[len(years)-1]
		last.Photos = append(last.Photos, cards[i])
	}
	return years
}

type photoPageData struct {
	Tree     app.TreeView
	Photo    photoCard
	Newer    string
	Older    string
	Position int
	Total    int
	Today    string
	TakenOn  string
	Caption  string
	Saved    string
	Error    string
}

func (d *photoPageData) setError(message string) { d.Error = message }

func (a *server) loadPhotoPage(w http.ResponseWriter, r *http.Request) (*photoPageData, bool) {
	v, ok := a.findTree(w, r)
	if !ok {
		return nil, false
	}
	photoID, err := uuid.Parse(r.PathValue("photo"))
	if err != nil {
		a.notFound(w, r)
		return nil, false
	}
	views, ok := a.listTreePhotos(w, r, v.ID)
	if !ok {
		return nil, false
	}
	cards := photoCards(localizerFrom(r.Context()).Locale(), views)
	for i := range cards {
		if cards[i].ID != photoID {
			continue
		}
		data := &photoPageData{Tree: v, Photo: cards[i], Position: i + 1, Total: len(cards), Today: userToday(r)}
		data.TakenOn, data.Caption = cards[i].TakenOn, cards[i].Caption
		if i > 0 {
			data.Newer = cards[i-1].ID.String()
		}
		if i+1 < len(cards) {
			data.Older = cards[i+1].ID.String()
		}
		return data, true
	}
	a.notFound(w, r)
	return nil, false
}

func (a *server) renderPhotoPage(w http.ResponseWriter, r *http.Request, status int, data *photoPageData) {
	a.render(w, r, status, &view{Template: "photo.html", Page: pageTrees, TitleKey: "photos.details", Data: data})
}

func (a *server) photoPage(w http.ResponseWriter, r *http.Request) {
	data, ok := a.loadPhotoPage(w, r)
	if !ok {
		return
	}
	if key, found := photoSavedMessages[r.URL.Query().Get(photoSavedParam)]; found {
		data.Saved = localizerFrom(r.Context()).T(key)
	}
	a.renderPhotoPage(w, r, http.StatusOK, data)
}

func photoPath(treeID, photoID string) string {
	return treesPath + "/" + treeID + "/photos/" + photoID
}

func (a *server) describePhoto(w http.ResponseWriter, r *http.Request) {
	data, ok := a.loadPhotoPage(w, r)
	if !ok {
		return
	}
	u, _ := currentUser(r.Context())
	data.TakenOn, data.Caption = r.PostFormValue("taken_on"), r.PostFormValue("caption")
	cmd := app.DescribePhotoCmd{ID: data.Photo.ID, OwnerID: u.ID, TakenOn: data.TakenOn, Caption: data.Caption, At: time.Now()}
	if _, err := a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		if errors.Is(err, photo.ErrNotFound) {
			a.notFound(w, r)
			return
		}
		a.formError(w, r, err, data, func(status int) { a.renderPhotoPage(w, r, status, data) })
		return
	}
	http.Redirect(w, r, photoPath(data.Tree.ID.String(), data.Photo.ID.String())+"?saved=described", http.StatusSeeOther)
}

func (a *server) photoIDs(w http.ResponseWriter, r *http.Request) (treeID, photoID uuid.UUID, ok bool) {
	treeID, err := uuid.Parse(r.PathValue("id"))
	if err == nil {
		photoID, err = uuid.Parse(r.PathValue("photo"))
	}
	if err != nil {
		a.notFound(w, r)
		return uuid.Nil, uuid.Nil, false
	}
	return treeID, photoID, true
}

func (a *server) setTreeCover(w http.ResponseWriter, r *http.Request) {
	treeID, photoID, ok := a.photoIDs(w, r)
	if !ok {
		return
	}
	u, _ := currentUser(r.Context())
	_, err := a.opts.Commands.Handle(r.Context(), app.SetTreeCoverCmd{TreeID: treeID, PhotoID: photoID, OwnerID: u.ID, At: time.Now()})
	switch {
	case errors.Is(err, tree.ErrNotFound), errors.Is(err, photo.ErrNotFound):
		a.notFound(w, r)
	case err != nil:
		a.fail(w, r, "Error setting the cover", err)
	default:
		http.Redirect(w, r, photoPath(treeID.String(), photoID.String())+"?saved=cover", http.StatusSeeOther)
	}
}

func (a *server) deletePhoto(w http.ResponseWriter, r *http.Request) {
	treeID, photoID, ok := a.photoIDs(w, r)
	if !ok {
		return
	}
	u, _ := currentUser(r.Context())
	_, err := a.opts.Commands.Handle(r.Context(), app.DeletePhotoCmd{ID: photoID, OwnerID: u.ID})
	switch {
	case errors.Is(err, photo.ErrNotFound):
		a.notFound(w, r)
	case err != nil:
		a.fail(w, r, "Error deleting photo", err)
	default:
		http.Redirect(w, r, treesPath+"/"+treeID.String()+"?saved=photo_deleted"+photosAnchor, http.StatusSeeOther)
	}
}

type comparePageData struct {
	Tree   app.TreeView
	Photos []photoCard
	Before photoCard
	After  photoCard
}

func pickPhoto(cards []photoCard, value string, fallback int) photoCard {
	if id, err := uuid.Parse(value); err == nil {
		for i := range cards {
			if cards[i].ID == id {
				return cards[i]
			}
		}
	}
	return cards[fallback]
}

func (a *server) comparePage(w http.ResponseWriter, r *http.Request) {
	v, ok := a.findTree(w, r)
	if !ok {
		return
	}
	views, ok := a.listTreePhotos(w, r, v.ID)
	if !ok {
		return
	}
	data := &comparePageData{Tree: v, Photos: photoCards(localizerFrom(r.Context()).Locale(), views)}
	if len(data.Photos) >= 2 {
		data.Before = pickPhoto(data.Photos, r.URL.Query().Get("before"), len(data.Photos)-1)
		data.After = pickPhoto(data.Photos, r.URL.Query().Get("after"), 0)
	}
	a.render(w, r, http.StatusOK, &view{Template: "compare.html", Page: pageTrees, TitleKey: "photos.compare_title", Data: data})
}

func (a *server) servePhoto(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	u, _ := currentUser(r.Context())
	result, err := a.opts.Queries.Handle(r.Context(), app.ReadPhotoQuery{ID: id, UserID: u.ID, Size: r.PathValue("size")})
	switch {
	case errors.Is(err, photo.ErrNotFound):
		a.notFound(w, r)
		return
	case err != nil:
		a.fail(w, r, "Error reading photo", err)
		return
	}
	file, ok := result.(app.PhotoFile)
	if !ok {
		a.fail(w, r, "Error reading photo", errUnexpectedResult)
		return
	}
	defer func() { _ = file.Body.Close() }()
	h := w.Header()
	h.Set("Content-Type", file.ContentType)
	h.Set("Cache-Control", photoCacheRule)
	h.Set("Content-Disposition", "inline")
	if _, err = io.Copy(w, file.Body); err != nil {
		a.opts.Log.WarnContext(r.Context(), "Error sending photo", "photo", id, "err", err)
	}
}

func (a *server) uploadLabel(w http.ResponseWriter, r *http.Request) {
	productID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	release, ok := a.waitForUploadSlot(w, r)
	if !ok {
		return
	}
	defer release()
	r.Body = http.MaxBytesReader(w, r.Body, photo.MaxBytes+1<<20)
	reader, err := r.MultipartReader()
	if err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	file, err := nextUpload(reader, labelField)
	if errors.Is(err, io.EOF) {
		err = errNoPhotos
	}
	if err == nil {
		u, _ := currentUser(r.Context())
		_, err = a.opts.Commands.Handle(r.Context(), app.UploadLabelCmd{ID: uuid.New(), ProductID: productID, ActorID: u.ID, Data: file.data, At: time.Now()})
	}
	if err != nil {
		a.labelError(w, r, err)
		return
	}
	http.Redirect(w, r, productsPath+"/"+productID.String()+"?saved=label", http.StatusSeeOther)
}

func (a *server) labelError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, product.ErrNotFound) || errors.Is(err, user.ErrForbidden) || errors.Is(err, photo.ErrNotFound) {
		a.notFound(w, r)
		return
	}
	message, ok := photoErrorMessage(r, err, "")
	if !ok {
		a.fail(w, r, "Error saving the label", err)
		return
	}
	v, found := a.findProduct(w, r)
	if !found {
		return
	}
	a.renderProductDetail(w, r, http.StatusUnprocessableEntity, &productDetailData{Product: v, Error: message})
}

func (a *server) deleteLabel(w http.ResponseWriter, r *http.Request) {
	productID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	u, _ := currentUser(r.Context())
	if _, err = a.opts.Commands.Handle(r.Context(), app.DeleteLabelCmd{ProductID: productID, ActorID: u.ID}); err != nil {
		a.labelError(w, r, err)
		return
	}
	http.Redirect(w, r, productsPath+"/"+productID.String()+"?saved=label_deleted", http.StatusSeeOther)
}

func userToday(r *http.Request) string {
	u, _ := currentUser(r.Context())
	loc, err := time.LoadLocation(u.Timezone)
	if err != nil {
		loc = time.UTC
	}
	return time.Now().In(loc).Format(time.DateOnly)
}

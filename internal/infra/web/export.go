package web

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/web/i18n"
	"github.com/google/uuid"
)

const byteOrderMark = "\ufeff"

type exportContent struct {
	view         app.ExportView
	trees        []app.TreeView
	applications []app.ApplicationView
	works        []app.WorkView
}

type exportFile struct {
	name string
	data []byte
}

func (a *server) exportData(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	loc, err := time.LoadLocation(u.Timezone)
	if err != nil {
		loc = time.UTC
	}
	now := time.Now().In(loc)
	content, err := a.exportContent(r, now)
	if err != nil {
		a.fail(w, r, "Error reading the data to export", err)
		return
	}
	localizer := localizerFrom(r.Context())
	files, err := exportFiles(localizer, content, now.Location())
	if err != nil {
		a.fail(w, r, "Error preparing the export", err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="bonsai-keeper-`+now.Format(time.DateOnly)+`.zip"`)
	w.Header().Set("Cache-Control", "no-store")
	if err = a.writeExport(w, r, files, content.view.Photos, now); err != nil {
		if r.Context().Err() == nil {
			a.opts.Log.ErrorContext(r.Context(), "Error writing the export", "err", err)
		}
		panic(http.ErrAbortHandler)
	}
}

func (a *server) exportContent(r *http.Request, now time.Time) (*exportContent, error) {
	u, _ := currentUser(r.Context())
	result, err := a.opts.Queries.Handle(r.Context(), app.ExportQuery{OwnerID: u.ID, At: now})
	if err != nil {
		return nil, err
	}
	view, ok := result.(app.ExportView)
	if !ok {
		return nil, errUnexpectedResult
	}
	c := &exportContent{view: view}
	for _, deleted := range []bool{false, true} {
		trees, err := a.listTrees(r, deleted)
		if err != nil {
			return nil, err
		}
		c.trees = append(c.trees, trees...)
	}
	if c.applications, err = a.listApplications(r, &app.ListApplicationsQuery{}); err != nil {
		return nil, err
	}
	if c.works, err = a.listWorks(r, app.ListWorksQuery{OwnerID: u.ID}); err != nil {
		return nil, err
	}
	return c, nil
}

func exportFiles(localizer i18n.Localizer, c *exportContent, location *time.Location) ([]exportFile, error) {
	trees, err := exportCSV(localizer, treeRecords(localizer, c.trees, location))
	if err != nil {
		return nil, err
	}
	history, err := exportCSV(localizer, historyRecords(localizer, c.applications, c.works))
	if err != nil {
		return nil, err
	}
	return []exportFile{
		{name: localizer.T("export.file.trees"), data: trees},
		{name: localizer.T("export.file.history"), data: history},
		{name: localizer.T("export.file.data"), data: c.view.Data},
	}, nil
}

func exportCSV(localizer i18n.Localizer, records [][]string) ([]byte, error) {
	buf := bytes.NewBufferString(byteOrderMark)
	writer := csv.NewWriter(buf)
	writer.Comma, _ = utf8.DecodeRuneInString(localizer.T("export.separator"))
	writer.UseCRLF = true
	if err := writer.WriteAll(records); err != nil {
		return nil, fmt.Errorf("failed to write csv: %w", err)
	}
	return buf.Bytes(), nil
}

func treeRecords(localizer i18n.Localizer, trees []app.TreeView, location *time.Location) [][]string {
	records := make([][]string, 0, len(trees)+1)
	records = append(records, []string{
		localizer.T("field.name"), localizer.T("field.species"), localizer.T("export.scientific_name"), localizer.T("field.acquired_on"),
		localizer.T("field.source"), localizer.T("field.status"), localizer.T("export.deleted_on"), localizer.T("field.notes"),
	})
	for i := range trees {
		t := &trees[i]
		source, deletedOn := "", ""
		if t.Source != "" {
			source = localizer.T("tree.source." + t.Source)
		}
		if !t.DeletedAt.IsZero() {
			deletedOn = t.DeletedAt.In(location).Format(time.DateOnly)
		}
		records = append(records, []string{
			t.Name, t.Species, t.ScientificName, t.AcquiredOn, source, localizer.T("tree.status." + t.Status), deletedOn, t.Notes,
		})
	}
	return records
}

func historyRecords(localizer i18n.Localizer, applications []app.ApplicationView, works []app.WorkView) [][]string {
	workCards := make([]workCard, 0, len(works))
	for i := range works {
		workCards = append(workCards, workCard{WorkView: works[i]})
	}
	entries := mergeHistory(applicationCards(localizer.Locale(), applications), workCards)
	records := make([][]string, 0, len(entries)+1)
	records = append(records, []string{
		localizer.T("field.date"), localizer.T("export.type"), localizer.T("export.detail"), localizer.T("field.method"),
		localizer.T("field.trees"), localizer.T("field.species"), localizer.T("field.notes"),
	})
	for _, e := range entries {
		if e.Work != nil {
			records = append(records, []string{
				e.On, localizer.T("export.work"), localizer.T("works.kind." + e.Work.Kind), "", refNames(e.Work.Trees), "", e.Work.Notes,
			})
			continue
		}
		records = append(records, []string{
			e.On, localizer.T("export.application"), joinDoses(e.Application.Products), localizer.T("product.method." + e.Application.Method),
			refNames(e.Application.Trees), refNames(e.Application.Species), e.Application.Notes,
		})
	}
	return records
}

func refNames(refs []app.NamedRef) string {
	names := make([]string, 0, len(refs))
	for _, ref := range refs {
		names = append(names, ref.Name)
	}
	return strings.Join(names, ", ")
}

func joinDoses(products app.ProductDoses) string {
	names := make([]string, 0, len(products))
	for i := range products {
		name := products[i].Name
		if products[i].Dose != "" {
			name += " (" + products[i].Dose + ")"
		}
		names = append(names, name)
	}
	return strings.Join(names, " + ")
}

func (a *server) writeExport(w http.ResponseWriter, r *http.Request, files []exportFile, photos []app.ExportPhotoView, now time.Time) error {
	localizer := localizerFrom(r.Context())
	archive := zip.NewWriter(w)
	extendDeadlines(w)
	for _, f := range files {
		if err := addToArchive(archive, f.name, zip.Deflate, now, f.data); err != nil {
			return err
		}
	}
	folders := newExportFolders(localizer)
	var missing []string
	var body bytes.Buffer
	for i := range photos {
		p := &photos[i]
		name := folders.fileName(p)
		extendDeadlines(w)
		err := a.readOriginal(r, p.ID, &body)
		if errors.Is(err, photo.ErrNotFound) {
			missing = append(missing, name)
			continue
		}
		if err != nil {
			return err
		}
		if err := addToArchive(archive, name, zip.Store, now, body.Bytes()); err != nil {
			return err
		}
	}
	if len(missing) > 0 {
		list := strings.Join(missing, "\n") + "\n"
		if err := addToArchive(archive, localizer.T("export.file.missing"), zip.Deflate, now, []byte(list)); err != nil {
			return err
		}
		a.opts.Log.WarnContext(r.Context(), "Photos missing from the export", "count", len(missing))
	}
	if err := archive.Close(); err != nil {
		return fmt.Errorf("failed to finish the export: %w", err)
	}
	return nil
}

func (a *server) readOriginal(r *http.Request, id uuid.UUID, body *bytes.Buffer) error {
	u, _ := currentUser(r.Context())
	result, err := a.opts.Queries.Handle(r.Context(), app.ReadPhotoQuery{ID: id, UserID: u.ID, Size: photo.Original.String()})
	if err != nil {
		return err
	}
	file, ok := result.(app.PhotoFile)
	if !ok {
		return errUnexpectedResult
	}
	defer func() { _ = file.Body.Close() }()
	body.Reset()
	if _, err = io.Copy(body, file.Body); err != nil {
		return fmt.Errorf("failed to read photo %s: %w", id, err)
	}
	return nil
}

func addToArchive(archive *zip.Writer, name string, method uint16, modified time.Time, data []byte) error {
	entry, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: method, Modified: modified})
	if err != nil {
		return fmt.Errorf("failed to add %s to the export: %w", name, err)
	}
	if _, err = entry.Write(data); err != nil {
		return fmt.Errorf("failed to write %s to the export: %w", name, err)
	}
	return nil
}

type exportFolders struct {
	photos string
	labels string
	names  map[uuid.UUID]string
	taken  map[string]bool
}

func newExportFolders(localizer i18n.Localizer) *exportFolders {
	return &exportFolders{
		photos: localizer.T("export.folder.photos"), labels: localizer.T("export.folder.labels"), names: map[uuid.UUID]string{}, taken: map[string]bool{},
	}
}

func (f *exportFolders) fileName(p *app.ExportPhotoView) string {
	root := f.photos
	if p.Label {
		root = f.labels
	}
	folder, ok := f.names[p.SubjectID]
	if !ok {
		folder = f.free(root + "/" + safeFileName(p.Subject, p.SubjectID))
		f.names[p.SubjectID] = folder
	}
	extension := p.Format
	if extension == photo.JPEG.String() {
		extension = "jpg"
	}
	return folder + "/" + p.TakenOn + "_" + p.ID.String() + "." + extension
}

func (f *exportFolders) free(folder string) string {
	name := folder
	for i := 2; f.taken[strings.ToLower(name)]; i++ {
		name = folder + " (" + strconv.Itoa(i) + ")"
	}
	f.taken[strings.ToLower(name)] = true
	return name
}

func safeFileName(name string, id uuid.UUID) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '-'
		}
		return r
	}, name)
	name = strings.Trim(name, " .")
	if name == "" {
		return id.String()
	}
	return name
}

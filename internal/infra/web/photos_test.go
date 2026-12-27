package web_test

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	newerPhoto = app.PhotoView{
		ID: uuid.New(), TreeID: balconyPomegranate.ID, TakenOn: "2026-05-01", Caption: "After the spring pruning", Width: 4000, Height: 3000,
		MediumWidth: 1600, MediumHeight: 1200, ThumbWidth: 480, ThumbHeight: 360, Cover: true,
	}
	middlePhoto = app.PhotoView{
		ID: uuid.New(), TreeID: balconyPomegranate.ID, TakenOn: "2025-09-10", Width: 3000, Height: 4000,
		MediumWidth: 1200, MediumHeight: 1600, ThumbWidth: 360, ThumbHeight: 480,
	}
	olderPhoto = app.PhotoView{
		ID: uuid.New(), TreeID: balconyPomegranate.ID, TakenOn: "2024-03-15", Caption: "Just bought", Width: 800, Height: 600,
		MediumWidth: 800, MediumHeight: 600, ThumbWidth: 480, ThumbHeight: 360,
	}
	treePhotos = []app.PhotoView{newerPhoto, middlePhoto, olderPhoto}
	labelID    = uuid.New()
)

func withPhotos(o *envOptions) {
	withTrees(o)
	o.photos = treePhotos
	o.files = map[uuid.UUID]string{newerPhoto.ID: "image/jpeg", olderPhoto.ID: "image/webp"}
}

type upload struct {
	field string
	name  string
	data  []byte
}

func photoFile(name string) upload {
	return upload{field: "photos", name: name, data: []byte("image of " + name)}
}

func (e *env) postFiles(t *testing.T, path string, files []upload, fetch bool) response {
	t.Helper()
	return serve(e.handler, e.newUpload(t, path, files, fetch))
}

func (e *env) newUpload(t *testing.T, path string, files []upload, fetch bool) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	require.NoError(t, writer.WriteField("note", "ignored"))
	for _, f := range files {
		part, err := writer.CreateFormFile(f.field, f.name)
		require.NoError(t, err)
		_, err = part.Write(f.data)
		require.NoError(t, err)
	}
	require.NoError(t, writer.Close())
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if fetch {
		req.Header.Set("X-Requested-With", "fetch")
	}
	e.logIn(req)
	return req
}

func jsonError(t *testing.T, resp response) string {
	t.Helper()
	require.Equal(t, "application/json; charset=utf-8", resp.Header.Get("Content-Type"))
	var body map[string]string
	require.NoError(t, json.Unmarshal([]byte(resp.Body), &body))
	return body["error"]
}

func treePath(parts ...string) string {
	return "/trees/" + balconyPomegranate.ID.String() + strings.Join(parts, "")
}

func photoURL(id uuid.UUID, parts ...string) string {
	return treePath("/photos/", id.String()) + strings.Join(parts, "")
}

func TestHandler_TreePagePhotos(t *testing.T) {
	t.Parallel()
	t.Run(`Given a tree with photos of three years,
	when its page is requested after an upload,
	then it shows the cover, the timeline by year, the compare link and the upload form`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withPhotos)

		resp := e.get(t, treePath("?saved=photos"), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "S&#39;han afegit les fotos.")
		require.Contains(t, resp.Body, `<img src="/photos/`+newerPhoto.ID.String()+`/medium" width="1600" height="1200" alt="Magraner del balcó, 01/05/2026">`)
		require.Contains(t, resp.Body, `Fotos <span class="bk-count">3</span>`)
		require.Contains(t, resp.Body, `href="`+treePath("/compare")+`"`)
		for _, year := range []string{"2026", "2025", "2024"} {
			require.Contains(t, resp.Body, `<h3 id="year-`+year+`">`+year+`</h3>`)
		}
		require.Contains(t, resp.Body, `<img src="/photos/`+middlePhoto.ID.String()+`/thumb" width="360" height="480" loading="lazy"`)
		require.Contains(t, resp.Body, `href="`+photoURL(olderPhoto.ID)+`"`)
		require.Contains(t, resp.Body, "Just bought")
		require.Contains(t, resp.Body, `data-photo="`+middlePhoto.ID.String()+`" data-pswp-src="/photos/`+middlePhoto.ID.String()+`/medium"`)
		require.Contains(t, resp.Body, `data-pswp-width="1200" data-pswp-height="1600" data-date="10/09/2025" data-caption="">`)
		require.Contains(t, resp.Body, `data-caption="Just bought"`)
		require.Contains(t, resp.Body, `href="`+photoURL(newerPhoto.ID)+`" data-gallery-open="`+newerPhoto.ID.String()+`"`)
		require.Contains(t, resp.Body, `data-gallery`)
		require.Contains(t, resp.Body, `data-next="Foto següent"`)
		require.Contains(t, resp.Body, "photoswipe@5.4.4/dist/umd/photoswipe-lightbox.umd.min.js")
		require.Contains(t, resp.Body, "/static/js/gallery.js?v=")
		require.Equal(t, 1, strings.Count(resp.Body, "bi-star-fill"))
		require.Contains(t, resp.Body, `action="`+treePath("/photos")+`" enctype="multipart/form-data"`)
		require.Contains(t, resp.Body, `data-max-bytes="`+strconv.Itoa(photo.MaxBytes)+`"`)
		require.Contains(t, resp.Body, `data-too-large="La foto supera els 20 MB."`)
		require.Contains(t, resp.Body, "fins a 20 MB cadascuna")
		require.Less(t, strings.Index(resp.Body, "year-2026"), strings.Index(resp.Body, "year-2024"))
		query, ok := e.queriesOf(app.ListTreePhotosQueryName)[0].(app.ListTreePhotosQuery)
		require.True(t, ok)
		require.Equal(t, app.ListTreePhotosQuery{TreeID: balconyPomegranate.ID, OwnerID: e.user.ID}, query)
	})

	t.Run(`Given a tree without photos,
	when its page is requested,
	then it invites to upload the first one and does not offer to compare`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withTrees).get(t, treePath(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "Encara no hi ha cap foto d&#39;aquest arbre.")
		require.NotContains(t, resp.Body, "/compare")
		require.NotContains(t, resp.Body, "bk-cover")
		require.NotContains(t, resp.Body, "photoswipe")
	})
}

func TestHandler_TreesPageCovers(t *testing.T) {
	t.Parallel()
	t.Run(`Given a tree with a cover and one without,
	when the trees page is requested,
	then the first shows the thumbnail and the second the tree icon`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withTrees(o)
			covered := balconyPomegranate
			covered.CoverID = newerPhoto.ID
			o.trees = []app.TreeView{covered, deadPine}
		})

		resp := e.get(t, "/trees", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `<img class="bk-tree-thumb" src="/photos/`+newerPhoto.ID.String()+`/thumb" alt="" loading="lazy">`)
		require.Equal(t, 1, strings.Count(resp.Body, "bk-tree-icon"))
	})
}

func TestHandler_UploadTreePhotos(t *testing.T) {
	t.Parallel()
	t.Run(`Given two photos sent without JavaScript,
	when they are uploaded,
	then one command per photo is sent and it redirects to the photos of the tree`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withTrees)

		resp := e.postFiles(t, treePath("/photos"), []upload{photoFile("a.jpg"), {field: "other", name: "x.jpg"}, photoFile("b.png")}, false)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, treePath("?saved=photos#photos"), resp.Header.Get("Location"))
		cmds := e.commandsOf(app.UploadTreePhotoCmdName)
		require.Len(t, cmds, 2)
		first, ok := cmds[0].(app.UploadTreePhotoCmd)
		require.True(t, ok)
		second, ok := cmds[1].(app.UploadTreePhotoCmd)
		require.True(t, ok)
		require.Equal(t, balconyPomegranate.ID, first.TreeID)
		require.Equal(t, e.user.ID, first.OwnerID)
		require.Equal(t, "image of a.jpg", string(first.Data))
		require.Equal(t, "image of b.png", string(second.Data))
		require.NotEqual(t, first.ID, second.ID)
		require.False(t, first.At.IsZero())
	})

	t.Run(`Given one photo sent by the upload script,
	when it is uploaded,
	then it answers no content`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withTrees)

		resp := e.postFiles(t, treePath("/photos"), []upload{photoFile("a.jpg")}, true)

		require.Equal(t, http.StatusNoContent, resp.StatusCode)
		require.Len(t, e.commandsOf(app.UploadTreePhotoCmdName), 1)
	})

	t.Run(`Given more photos than allowed at once,
	when they are uploaded without JavaScript,
	then the first ones are saved and it explains the limit`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withPhotos)
		files := make([]upload, 0, 11)
		for i := range 11 {
			files = append(files, photoFile("photo-"+strconv.Itoa(i)+".jpg"))
		}

		resp := e.postFiles(t, treePath("/photos"), files, false)

		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		require.Contains(t, resp.Body, "Puja com a màxim 10 fotos alhora.")
		require.Contains(t, resp.Body, "<h1>Magraner del balcó</h1>")
		require.Len(t, e.commandsOf(app.UploadTreePhotoCmdName), 10)
	})

	t.Run(`Given a photo over the size limit,
	when it is uploaded,
	then it is rejected without sending any command`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withTrees)

		resp := e.postFiles(t, treePath("/photos"), []upload{{field: "photos", name: "huge.jpg", data: make([]byte, photo.MaxBytes+1)}}, true)

		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		require.Equal(t, "«huge.jpg»: La foto supera els 20 MB.", jsonError(t, resp))
		require.Empty(t, e.commandsOf(app.UploadTreePhotoCmdName))
	})

	errorCases := []struct {
		name            string
		files           []upload
		commandErr      error
		fetch           bool
		expectedStatus  int
		expectedMessage string
	}{
		{name: "no photo", fetch: true, expectedStatus: http.StatusUnprocessableEntity, expectedMessage: "Tria almenys una foto."},
		{
			name: "an unsupported photo", files: []upload{photoFile("IMG_1.HEIC")}, commandErr: photo.ErrUnsupportedFormat, fetch: true,
			expectedStatus: http.StatusUnprocessableEntity, expectedMessage: "«IMG_1.HEIC»: Aquest format no s&#39;admet",
		},
		{
			name: "too many pixels", files: []upload{photoFile("pano.jpg")}, commandErr: photo.ErrTooManyPixels,
			expectedStatus: http.StatusUnprocessableEntity, expectedMessage: "«pano.jpg»: La foto té massa píxels (com a màxim 50 megapíxels).",
		},
		{
			name: "a photo that needs too much memory", files: []upload{photoFile("print.png")}, commandErr: photo.ErrTooDemanding,
			expectedStatus:  http.StatusUnprocessableEntity,
			expectedMessage: "«print.png»: Aquesta foto necessita massa memòria per processar-la. Desa-la com a JPEG normal o amb menys píxels.",
		},
		{name: "an unknown tree", files: []upload{photoFile("a.jpg")}, commandErr: tree.ErrNotFound, expectedStatus: http.StatusNotFound},
		{name: "an unknown tree and the script", files: []upload{photoFile("a.jpg")}, commandErr: tree.ErrNotFound, fetch: true, expectedStatus: http.StatusNotFound},
		{name: "a failing command", files: []upload{photoFile("a.jpg")}, commandErr: errTest, expectedStatus: http.StatusInternalServerError},
		{
			name: "a failing command and the script", files: []upload{photoFile("a.jpg")}, commandErr: errTest, fetch: true,
			expectedStatus: http.StatusInternalServerError, expectedMessage: "Alguna cosa ha fallat",
		},
	}
	for _, tt := range errorCases {
		t.Run(`Given `+tt.name+`,
		when the photos are uploaded,
		then it answers with the error`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withTrees(o)
				o.commandErrs[app.UploadTreePhotoCmdName] = tt.commandErr
			})

			resp := e.postFiles(t, treePath("/photos"), tt.files, tt.fetch)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			if tt.fetch {
				message := jsonError(t, resp)
				if tt.expectedMessage != "" {
					require.Contains(t, message, strings.ReplaceAll(tt.expectedMessage, "&#39;", "'"))
				}
				return
			}
			if tt.expectedMessage != "" {
				require.Contains(t, resp.Body, tt.expectedMessage)
			}
		})
	}

	t.Run(`Given a form that is not multipart,
	when it is posted,
	then it answers bad request`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withTrees).post(t, treePath("/photos"), url.Values{"photos": {"x"}}, true)

		require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run(`Given a wrong tree id,
	when photos are posted,
	then it answers not found`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withTrees).postFiles(t, "/trees/nope/photos", []upload{photoFile("a.jpg")}, false)

		require.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

func TestHandler_PhotoPage(t *testing.T) {
	t.Parallel()
	t.Run(`Given a photo in the middle of the timeline,
	when its page is requested,
	then it shows the photo, the navigation and the forms`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withPhotos).get(t, photoURL(middlePhoto.ID), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "<h1>10/09/2025</h1>")
		require.Contains(t, resp.Body, "Magraner del balcó · 2 de 3")
		require.Contains(t, resp.Body, `<img src="/photos/`+middlePhoto.ID.String()+`/medium" width="1200" height="1600"`)
		require.Contains(t, resp.Body, `href="/photos/`+middlePhoto.ID.String()+`/original"`)
		require.Contains(t, resp.Body, "Mida original (3000 × 4000)")
		require.Contains(t, resp.Body, `href="`+photoURL(newerPhoto.ID)+`" rel="prev"`)
		require.Contains(t, resp.Body, `href="`+photoURL(olderPhoto.ID)+`" rel="next"`)
		require.Contains(t, resp.Body, `name="taken_on" value="2025-09-10" max="`)
		require.Contains(t, resp.Body, `action="`+photoURL(middlePhoto.ID, "/cover")+`"`)
		require.Contains(t, resp.Body, `action="`+photoURL(middlePhoto.ID, "/delete")+`" data-confirm=`)
		require.Contains(t, resp.Body, `href="`+treePath("#photos")+`"`)
	})

	t.Run(`Given the cover photo,
	when its page is requested after changing its caption,
	then it says it is the cover and has no newer photo`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withPhotos).get(t, photoURL(newerPhoto.ID, "?saved=described"), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "S&#39;ha desat la foto.")
		require.Contains(t, resp.Body, "És la portada de l&#39;arbre")
		require.Contains(t, resp.Body, `value="After the spring pruning"`)
		require.NotContains(t, resp.Body, `rel="prev"`)
		require.NotContains(t, resp.Body, "/cover")
	})

	for _, path := range []string{photoURL(uuid.New()), treePath("/photos/nope"), "/trees/" + uuid.NewString() + "/photos/" + newerPhoto.ID.String()} {
		t.Run(`Given the unknown path `+path+`,
		when it is requested,
		then it answers not found`, func(t *testing.T) {
			t.Parallel()

			resp := newEnv(t, withPhotos).get(t, path, true)

			require.Equal(t, http.StatusNotFound, resp.StatusCode)
		})
	}
}

func TestHandler_DescribePhoto(t *testing.T) {
	t.Parallel()
	form := url.Values{"taken_on": {"2025-09-11"}, "caption": {"Repotted"}}
	tests := []struct {
		name             string
		commandErr       error
		expectedStatus   int
		expectedLocation string
		expectedBody     string
	}{
		{name: "valid data", expectedStatus: http.StatusSeeOther, expectedLocation: photoURL(middlePhoto.ID, "?saved=described")},
		{
			name: "a date after today", commandErr: photo.ErrInvalidTakenOn, expectedStatus: http.StatusUnprocessableEntity,
			expectedBody: "Posa una data vàlida que no sigui posterior a avui.",
		},
		{name: "a photo that is gone", commandErr: photo.ErrNotFound, expectedStatus: http.StatusNotFound},
		{name: "a failing command", commandErr: errTest, expectedStatus: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the photo is described,
		then it answers the expected result`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withPhotos(o)
				o.commandErrs[app.DescribePhotoCmdName] = tt.commandErr
			})

			resp := e.post(t, photoURL(middlePhoto.ID), form, true)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			require.Equal(t, tt.expectedLocation, resp.Header.Get("Location"))
			if tt.expectedBody != "" {
				require.Contains(t, resp.Body, tt.expectedBody)
				require.Contains(t, resp.Body, `value="Repotted"`)
				require.Contains(t, resp.Body, `value="2025-09-11"`)
			}
			cmd, ok := e.commandsOf(app.DescribePhotoCmdName)[0].(app.DescribePhotoCmd)
			require.True(t, ok)
			require.Equal(t, middlePhoto.ID, cmd.ID)
			require.Equal(t, e.user.ID, cmd.OwnerID)
			require.Equal(t, "2025-09-11", cmd.TakenOn)
			require.Equal(t, "Repotted", cmd.Caption)
		})
	}
}

func TestHandler_PhotoActions(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name             string
		path             string
		command          string
		commandErr       error
		expectedStatus   int
		expectedLocation string
	}{
		{
			name: "a new cover", path: photoURL(olderPhoto.ID, "/cover"), command: app.SetTreeCoverCmdName,
			expectedStatus: http.StatusSeeOther, expectedLocation: photoURL(olderPhoto.ID, "?saved=cover"),
		},
		{
			name: "a cover of another tree", path: photoURL(olderPhoto.ID, "/cover"),
			command: app.SetTreeCoverCmdName, commandErr: photo.ErrNotFound, expectedStatus: http.StatusNotFound,
		},
		{
			name: "a cover of an unknown tree", path: photoURL(olderPhoto.ID, "/cover"),
			command: app.SetTreeCoverCmdName, commandErr: tree.ErrNotFound, expectedStatus: http.StatusNotFound,
		},
		{
			name: "a failing cover", path: photoURL(olderPhoto.ID, "/cover"),
			command: app.SetTreeCoverCmdName, commandErr: errTest, expectedStatus: http.StatusInternalServerError,
		},
		{
			name: "a deleted photo", path: photoURL(olderPhoto.ID, "/delete"), command: app.DeletePhotoCmdName,
			expectedStatus: http.StatusSeeOther, expectedLocation: treePath("?saved=photo_deleted#photos"),
		},
		{
			name: "an unknown photo to delete", path: photoURL(olderPhoto.ID, "/delete"),
			command: app.DeletePhotoCmdName, commandErr: photo.ErrNotFound, expectedStatus: http.StatusNotFound,
		},
		{
			name: "a failing delete", path: photoURL(olderPhoto.ID, "/delete"),
			command: app.DeletePhotoCmdName, commandErr: errTest, expectedStatus: http.StatusInternalServerError,
		},
		{name: "a wrong photo id", path: treePath("/photos/nope/delete"), command: app.DeletePhotoCmdName, expectedStatus: http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the form is posted,
		then it answers the expected result`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withPhotos(o)
				o.commandErrs[tt.command] = tt.commandErr
			})

			resp := e.post(t, tt.path, url.Values{}, true)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			require.Equal(t, tt.expectedLocation, resp.Header.Get("Location"))
			if tt.path == treePath("/photos/nope/delete") {
				require.Empty(t, e.commandsOf(tt.command))
				return
			}
			switch cmd := e.commandsOf(tt.command)[0].(type) {
			case app.SetTreeCoverCmd:
				require.Equal(t, app.SetTreeCoverCmd{TreeID: balconyPomegranate.ID, PhotoID: olderPhoto.ID, OwnerID: e.user.ID, At: cmd.At}, cmd)
			case app.DeletePhotoCmd:
				require.Equal(t, app.DeletePhotoCmd{ID: olderPhoto.ID, OwnerID: e.user.ID}, cmd)
			default:
				t.Fatalf("unexpected command %T", cmd)
			}
		})
	}
}

func TestHandler_ComparePage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name           string
		query          string
		expectedBefore app.PhotoView
		expectedAfter  app.PhotoView
	}{
		{name: "no choice", expectedBefore: olderPhoto, expectedAfter: newerPhoto},
		{name: "two chosen photos", query: "?before=" + middlePhoto.ID.String() + "&after=" + olderPhoto.ID.String(), expectedBefore: middlePhoto, expectedAfter: olderPhoto},
		{name: "unknown photos", query: "?before=" + uuid.NewString() + "&after=nope", expectedBefore: olderPhoto, expectedAfter: newerPhoto},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the compare page is requested,
		then it shows the chosen photos side by side`, func(t *testing.T) {
			t.Parallel()

			resp := newEnv(t, withPhotos).get(t, treePath("/compare", tt.query), true)

			require.Equal(t, http.StatusOK, resp.StatusCode)
			require.Contains(t, resp.Body, "<h1>Compara fotos</h1>")
			before := strings.Index(resp.Body, `<figure class="bk-compare-photo">`)
			require.Positive(t, before)
			figures := resp.Body[before:]
			require.Less(t, strings.Index(figures, tt.expectedBefore.ID.String()+"/medium"), strings.Index(figures, tt.expectedAfter.ID.String()+"/medium"))
			require.Contains(t, figures, "<strong>Abans</strong>")
			require.Contains(t, figures, "<strong>Després</strong>")
			require.Regexp(t, `id="before"[\s\S]*<option value="`+tt.expectedBefore.ID.String()+`" selected>`, resp.Body)
			require.Regexp(t, `id="after"[\s\S]*<option value="`+tt.expectedAfter.ID.String()+`" selected>`, resp.Body)
			require.Contains(t, resp.Body, "data-autosubmit-button")
		})
	}

	t.Run(`Given a tree with only one photo,
	when the compare page is requested,
	then it explains that two photos are needed`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withPhotos(o)
			o.photos = []app.PhotoView{newerPhoto}
		})

		resp := e.get(t, treePath("/compare"), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "Cal tenir almenys dues fotos per comparar-les.")
		require.NotContains(t, resp.Body, "bk-compare-photo")
	})

	t.Run(`Given an unknown tree,
	when its compare page is requested,
	then it answers not found`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withPhotos).get(t, "/trees/"+uuid.NewString()+"/compare", true)

		require.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

func TestHandler_ServePhoto(t *testing.T) {
	t.Parallel()
	t.Run(`Given an own photo,
	when its thumbnail is requested,
	then it sends the image with a long private cache`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withPhotos)

		resp := e.get(t, "/photos/"+olderPhoto.ID.String()+"/thumb", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Equal(t, "image/webp", resp.Header.Get("Content-Type"))
		require.Equal(t, "private, max-age=31536000, immutable", resp.Header.Get("Cache-Control"))
		require.Equal(t, "nosniff", resp.Header.Get("X-Content-Type-Options"))
		require.Equal(t, "thumb bytes", resp.Body)
		query, ok := e.queriesOf(app.ReadPhotoQueryName)[0].(app.ReadPhotoQuery)
		require.True(t, ok)
		require.Equal(t, app.ReadPhotoQuery{ID: olderPhoto.ID, UserID: e.user.ID, Size: "thumb"}, query)
	})

	for _, path := range []string{"/photos/" + uuid.NewString() + "/thumb", "/photos/nope/thumb", "/photos/" + olderPhoto.ID.String() + "/huge"} {
		t.Run(`Given the unknown photo path `+path+`,
		when it is requested,
		then it answers not found`, func(t *testing.T) {
			t.Parallel()

			resp := newEnv(t, withPhotos).get(t, path, true)

			require.Equal(t, http.StatusNotFound, resp.StatusCode)
		})
	}

	t.Run(`Given no session,
	when a photo is requested,
	then it redirects to the login`, func(t *testing.T) {
		t.Parallel()

		e := newEnv(t, withPhotos)

		resp := e.get(t, "/photos/"+olderPhoto.ID.String()+"/thumb", false)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Empty(t, e.queriesOf(app.ReadPhotoQueryName))
	})
}

func withLabels(o *envOptions) {
	withProducts(false)(o)
	labelled := nettle
	labelled.LabelID = labelID
	catalogLabel := duaxo
	catalogLabel.LabelID = uuid.New()
	o.products = []app.ProductView{catalogLabel, bioRend, labelled}
}

func TestHandler_ProductLabel(t *testing.T) {
	t.Parallel()
	t.Run(`Given an own product with a label photo,
	when its page is requested after saving the photo,
	then it shows the photo and the forms to replace and delete it`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withLabels).get(t, "/products/"+nettle.ID.String()+"?saved=label", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "S&#39;ha desat la foto de l&#39;etiqueta.")
		require.Contains(t, resp.Body, `<img src="/photos/`+labelID.String()+`/medium" alt="Etiqueta de Purí d&#39;ortiga">`)
		require.Contains(t, resp.Body, "Canvia la foto de l&#39;etiqueta")
		require.Contains(t, resp.Body, `action="/products/`+nettle.ID.String()+`/label" enctype="multipart/form-data"`)
		require.Contains(t, resp.Body, `action="/products/`+nettle.ID.String()+`/label/delete"`)
	})

	t.Run(`Given an own product without label photo,
	when its page is requested,
	then it offers to upload one`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withProducts(false)).get(t, "/products/"+nettle.ID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "Encara no hi ha cap foto de l&#39;etiqueta.")
		require.Contains(t, resp.Body, "Puja una foto de l&#39;etiqueta")
		require.NotContains(t, resp.Body, "/label/delete")
	})

	t.Run(`Given a catalog product with a label that the member cannot edit,
	when its page is requested,
	then it shows the photo without forms`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withLabels).get(t, "/products/"+duaxo.ID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "Foto de l&#39;etiqueta")
		require.NotContains(t, resp.Body, "/label")
	})

	uploads := []struct {
		name             string
		files            []upload
		commandErr       error
		expectedStatus   int
		expectedLocation string
		expectedBody     string
	}{
		{
			name: "a label photo", files: []upload{{field: "label", name: "label.jpg", data: []byte("label")}},
			expectedStatus: http.StatusSeeOther, expectedLocation: "/products/" + nettle.ID.String() + "?saved=label",
		},
		{name: "no photo", expectedStatus: http.StatusUnprocessableEntity, expectedBody: "Tria almenys una foto."},
		{
			name: "an invalid image", files: []upload{{field: "label", name: "label.jpg", data: []byte("label")}}, commandErr: photo.ErrInvalidImage,
			expectedStatus: http.StatusUnprocessableEntity, expectedBody: "El fitxer no és una imatge vàlida.",
		},
		{
			name: "a product the user cannot edit", files: []upload{{field: "label", name: "l.jpg", data: []byte("l")}},
			commandErr: user.ErrForbidden, expectedStatus: http.StatusNotFound,
		},
		{name: "a failing command", files: []upload{{field: "label", name: "l.jpg", data: []byte("l")}}, commandErr: errTest, expectedStatus: http.StatusInternalServerError},
	}
	for _, tt := range uploads {
		t.Run(`Given `+tt.name+`,
		when the label is uploaded,
		then it answers the expected result`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withProducts(false)(o)
				o.commandErrs[app.UploadLabelCmdName] = tt.commandErr
			})

			resp := e.postFiles(t, "/products/"+nettle.ID.String()+"/label", tt.files, false)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			require.Equal(t, tt.expectedLocation, resp.Header.Get("Location"))
			if tt.expectedBody != "" {
				require.Contains(t, resp.Body, tt.expectedBody)
				require.Contains(t, resp.Body, "<h1>Purí d&#39;ortiga</h1>")
			}
			if len(tt.files) == 0 {
				require.Empty(t, e.commandsOf(app.UploadLabelCmdName))
				return
			}
			cmd, ok := e.commandsOf(app.UploadLabelCmdName)[0].(app.UploadLabelCmd)
			require.True(t, ok)
			require.Equal(t, nettle.ID, cmd.ProductID)
			require.Equal(t, e.user.ID, cmd.ActorID)
			require.Equal(t, tt.files[0].data, cmd.Data)
		})
	}

	deletes := []struct {
		name             string
		path             string
		commandErr       error
		expectedStatus   int
		expectedLocation string
	}{
		{
			name: "a label", path: "/products/" + nettle.ID.String() + "/label/delete", expectedStatus: http.StatusSeeOther,
			expectedLocation: "/products/" + nettle.ID.String() + "?saved=label_deleted",
		},
		{name: "a product without label", path: "/products/" + nettle.ID.String() + "/label/delete", commandErr: photo.ErrNotFound, expectedStatus: http.StatusNotFound},
		{name: "a wrong product id", path: "/products/nope/label/delete", expectedStatus: http.StatusNotFound},
		{name: "a failing delete", path: "/products/" + nettle.ID.String() + "/label/delete", commandErr: errTest, expectedStatus: http.StatusInternalServerError},
	}
	for _, tt := range deletes {
		t.Run(`Given `+tt.name+`,
		when the label is deleted,
		then it answers the expected result`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withLabels(o)
				o.commandErrs[app.DeleteLabelCmdName] = tt.commandErr
			})

			resp := e.post(t, tt.path, url.Values{}, true)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			require.Equal(t, tt.expectedLocation, resp.Header.Get("Location"))
		})
	}
}

func TestHandler_UploadsAtOnce(t *testing.T) {
	t.Parallel()
	const uploads, allowed = 8, 3
	paths := map[string]struct {
		path  string
		field string
	}{
		"photos of a tree":   {path: treePath("/photos"), field: "photos"},
		"labels of products": {path: "/products/" + uuid.NewString() + "/label", field: "label"},
	}
	for name, tt := range paths {
		t.Run(`Given many `+name+` sent at once,
		when they are uploaded,
		then only a few are kept in memory and the others wait for their turn`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, withTrees)
			started, release := make(chan struct{}, uploads), make(chan struct{})
			e.commands.HandleFunc = func(context.Context, cqs.Command) ([]event.Event, error) {
				started <- struct{}{}
				<-release
				return nil, nil
			}
			statuses := make(chan int, uploads)
			for range uploads {
				req := e.newUpload(t, tt.path, []upload{{field: tt.field, name: "a.jpg", data: []byte("image")}}, false)
				go func() { statuses <- serve(e.handler, req).StatusCode }()
			}
			for range allowed {
				<-started
			}

			require.Never(t, func() bool { return len(started) > 0 }, 200*time.Millisecond, 10*time.Millisecond)
			close(release)

			for range uploads {
				require.Equal(t, http.StatusSeeOther, <-statuses)
			}
		})
	}
}

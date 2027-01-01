package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
)

type testWorkImage struct {
	ID       int64  `json:"id"`
	URL      string `json:"url"`
	ThumbURL string `json:"thumb_url"`
	Sort     int    `json:"sort"`
}

func newWorkTestServer(t *testing.T) *Server {
	t.Helper()
	s := newTestServer(t)
	s.cfg.DataDir = t.TempDir()
	if err := os.MkdirAll(filepath.Join(s.cfg.DataDir, "uploads", "thumbs"), 0o755); err != nil {
		t.Fatal(err)
	}
	return s
}

func workTestRouter(s *Server) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/works", s.workList)
	r.GET("/api/works/heatmap", s.workHeatmap)
	r.GET("/api/works/:id", s.workDetail)
	r.PUT("/api/work-records/:record_id", s.updateWorkRecord)
	r.DELETE("/api/work-records/:record_id", s.deleteWorkRecord)
	r.POST("/api/work-records/:record_id/images", s.uploadWorkRecordImages)
	r.PUT("/api/work-records/:record_id/cover", s.setWorkRecordCover)
	r.DELETE("/api/work-record-images/:image_id", s.deleteWorkRecordImage)
	return r
}

func insertTestWork(t *testing.T, s *Server, name, updatedAt string) int64 {
	t.Helper()
	res, err := s.db.Exec(`INSERT INTO works (calligrapher, script, name, note, created_at, updated_at) VALUES (?,?,?,?,?,?)`, "测试书家", "楷书", name, "", updatedAt, updatedAt)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

func insertTestRecord(t *testing.T, s *Server, workID int64, date, version string) int64 {
	t.Helper()
	res, err := s.db.Exec(`INSERT INTO work_records (work_id, written_date, version, note, created_at) VALUES (?,?,?,?,?)`, workID, date, version, "", "2026-01-01 00:00:00")
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

func TestWorkListDefaultsToLatestWrittenDate(t *testing.T) {
	s := newWorkTestServer(t)
	r := workTestRouter(s)
	older := insertTestWork(t, s, "较早书写", "2026-12-30 00:00:00")
	insertTestRecord(t, s, older, "2026-01-01", "第一稿")
	newer := insertTestWork(t, s, "较晚书写", "2026-01-01 00:00:00")
	insertTestRecord(t, s, newer, "2026-02-01", "第一稿")
	insertTestWork(t, s, "暂无记录", "2026-12-31 00:00:00")

	w := performJSON(r, http.MethodGet, "/api/works", nil, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("list status = %d, body = %s", w.Code, w.Body.String())
	}
	var response struct {
		List []struct {
			Name string `json:"name"`
		} `json:"list"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if len(response.List) != 3 || response.List[0].Name != "较晚书写" || response.List[1].Name != "较早书写" || response.List[2].Name != "暂无记录" {
		t.Fatalf("unexpected work order: %+v", response.List)
	}
}

func TestUpdateWorkRecord(t *testing.T) {
	s := newWorkTestServer(t)
	r := workTestRouter(s)
	workID := insertTestWork(t, s, "测试作品", "2000-01-01 00:00:00")
	recordID := insertTestRecord(t, s, workID, "2026-01-01", "第一稿")
	otherID := insertTestRecord(t, s, workID, "2026-01-02", "第二稿")

	body := gin.H{"written_date": "2026-01-03", "version": " 修订稿 ", "note": " 新的笔记 "}
	w := performJSON(r, http.MethodPut, fmt.Sprintf("/api/work-records/%d", recordID), body, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("update status = %d, body = %s", w.Code, w.Body.String())
	}
	var date, version, note, updatedAt string
	if err := s.db.QueryRow(`SELECT written_date, version, note FROM work_records WHERE id = ?`, recordID).Scan(&date, &version, &note); err != nil {
		t.Fatal(err)
	}
	if date != "2026-01-03" || version != "修订稿" || note != "新的笔记" {
		t.Fatalf("unexpected record: %q %q %q", date, version, note)
	}
	if err := s.db.QueryRow(`SELECT updated_at FROM works WHERE id = ?`, workID).Scan(&updatedAt); err != nil {
		t.Fatal(err)
	}
	if updatedAt == "2000-01-01 00:00:00" {
		t.Fatal("parent work updated_at was not refreshed")
	}

	if w := performJSON(r, http.MethodPut, "/api/work-records/99999", body, nil); w.Code != http.StatusNotFound {
		t.Fatalf("missing record status = %d", w.Code)
	}
	conflict := gin.H{"written_date": "2026-01-02", "version": "第二稿", "note": ""}
	if w := performJSON(r, http.MethodPut, fmt.Sprintf("/api/work-records/%d", recordID), conflict, nil); w.Code != http.StatusConflict {
		t.Fatalf("conflict status = %d, body = %s", w.Code, w.Body.String())
	}
	if w := performJSON(r, http.MethodPut, fmt.Sprintf("/api/work-records/%d", otherID), gin.H{"written_date": ""}, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("empty date status = %d", w.Code)
	}
}

func uploadTestImages(t *testing.T, r http.Handler, recordID int64, names ...string) (*httptest.ResponseRecorder, []testWorkImage) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for i, name := range names {
		part, err := writer.CreateFormFile("files", name)
		if err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rect(0, 0, 2+i, 2))
		if err := png.Encode(part, img); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/work-records/%d/images", recordID), &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var images []testWorkImage
	if w.Code == http.StatusCreated {
		if err := json.Unmarshal(w.Body.Bytes(), &images); err != nil {
			t.Fatal(err)
		}
	}
	return w, images
}

func TestWorkRecordImagesAppendAndDelete(t *testing.T) {
	s := newWorkTestServer(t)
	r := workTestRouter(s)
	workID := insertTestWork(t, s, "多图作品", "2026-01-01 00:00:00")
	recordID := insertTestRecord(t, s, workID, "2026-01-01", "第一稿")

	w, first := uploadTestImages(t, r, recordID, "one.png", "two.png")
	if w.Code != http.StatusCreated || len(first) != 2 {
		t.Fatalf("first upload status = %d, body = %s", w.Code, w.Body.String())
	}
	if first[0].Sort != 0 || first[1].Sort != 1 {
		t.Fatalf("unexpected first sort values: %+v", first)
	}
	w, second := uploadTestImages(t, r, recordID, "three.png")
	if w.Code != http.StatusCreated || len(second) != 1 || second[0].Sort != 2 {
		t.Fatalf("second upload status = %d, body = %s, images = %+v", w.Code, w.Body.String(), second)
	}

	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM work_record_images WHERE record_id = ?`, recordID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Fatalf("image count = %d, want 3", count)
	}
	for _, img := range first {
		if _, err := os.Stat(filepath.Join(s.cfg.DataDir, "uploads", filepath.Base(img.URL))); err != nil {
			t.Fatalf("old image was removed: %v", err)
		}
	}

	w = performJSON(r, http.MethodGet, fmt.Sprintf("/api/works/%d", workID), nil, nil)
	var detail struct {
		Records []struct {
			Images []testWorkImage `json:"images"`
		} `json:"records"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusOK || len(detail.Records) != 1 || len(detail.Records[0].Images) != 3 {
		t.Fatalf("detail status = %d, body = %s", w.Code, w.Body.String())
	}

	removed := first[0]
	w = performJSON(r, http.MethodDelete, fmt.Sprintf("/api/work-record-images/%d", removed.ID), nil, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("delete image status = %d, body = %s", w.Code, w.Body.String())
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM work_record_images WHERE record_id = ?`, recordID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("image count after delete = %d, want 2", count)
	}
	if _, err := os.Stat(filepath.Join(s.cfg.DataDir, "uploads", filepath.Base(removed.URL))); !os.IsNotExist(err) {
		t.Fatalf("deleted original still exists, err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(s.cfg.DataDir, "uploads", "thumbs", filepath.Base(removed.ThumbURL))); !os.IsNotExist(err) {
		t.Fatalf("deleted thumbnail still exists, err = %v", err)
	}
}

func TestWorkCoverFollowsLatestRecord(t *testing.T) {
	s := newWorkTestServer(t)
	r := workTestRouter(s)
	workID := insertTestWork(t, s, "封面作品", "2026-01-01 00:00:00")
	emptyWorkID := insertTestWork(t, s, "无图作品", "2026-01-01 00:00:00")
	olderID := insertTestRecord(t, s, workID, "2026-01-01", "第一稿")
	latestID := insertTestRecord(t, s, workID, "2026-02-01", "第二稿")
	_, olderImages := uploadTestImages(t, r, olderID, "old-one.png")
	_, latestImages := uploadTestImages(t, r, latestID, "new-one.png", "new-two.png")

	covers := func() map[int64]string {
		t.Helper()
		w := performJSON(r, http.MethodGet, "/api/works", nil, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("list status = %d, body = %s", w.Code, w.Body.String())
		}
		var response struct {
			List []struct {
				ID       int64  `json:"id"`
				CoverURL string `json:"cover_url"`
			} `json:"list"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		result := map[int64]string{}
		for _, work := range response.List {
			result[work.ID] = work.CoverURL
		}
		return result
	}

	if got := covers()[workID]; got != latestImages[0].URL {
		t.Fatalf("initial cover = %q, want %q", got, latestImages[0].URL)
	}
	if got := covers()[emptyWorkID]; got != "" {
		t.Fatalf("empty work cover = %q, want empty", got)
	}

	w := performJSON(r, http.MethodPut, fmt.Sprintf("/api/work-records/%d/cover", latestID), gin.H{"image_id": latestImages[1].ID}, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("set cover status = %d, body = %s", w.Code, w.Body.String())
	}
	if got := covers()[workID]; got != latestImages[1].URL {
		t.Fatalf("updated cover = %q, want %q", got, latestImages[1].URL)
	}
	w = performJSON(r, http.MethodGet, fmt.Sprintf("/api/works/%d", workID), nil, nil)
	var detail struct {
		Records []struct {
			ID     int64           `json:"id"`
			Images []testWorkImage `json:"images"`
		} `json:"records"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if len(detail.Records) != 2 || detail.Records[0].ID != latestID || detail.Records[0].Images[0].ID != latestImages[1].ID {
		t.Fatalf("cover image was not moved first: %+v", detail.Records)
	}

	_, additional := uploadTestImages(t, r, olderID, "old-two.png")
	olderImages = append(olderImages, additional...)
	w = performJSON(r, http.MethodPut, fmt.Sprintf("/api/work-records/%d/cover", olderID), gin.H{"image_id": olderImages[1].ID}, nil)
	if w.Code != http.StatusOK || covers()[workID] != latestImages[1].URL {
		t.Fatal("changing an older record cover changed the work cover")
	}
	w = performJSON(r, http.MethodPut, fmt.Sprintf("/api/work-records/%d/cover", latestID), gin.H{"image_id": olderImages[0].ID}, nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("cross-record cover status = %d, want 404", w.Code)
	}

	w = performJSON(r, http.MethodDelete, fmt.Sprintf("/api/work-records/%d", latestID), nil, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("delete latest record status = %d, body = %s", w.Code, w.Body.String())
	}
	if got := covers()[workID]; got != olderImages[1].URL {
		t.Fatalf("fallback cover = %q, want %q", got, olderImages[1].URL)
	}
	w = performJSON(r, http.MethodDelete, fmt.Sprintf("/api/work-records/%d", olderID), nil, nil)
	if w.Code != http.StatusOK || covers()[workID] != "" {
		t.Fatal("cover was not cleared after deleting all records")
	}
}

func TestWorkHeatmapCountsImages(t *testing.T) {
	s := newWorkTestServer(t)
	r := workTestRouter(s)
	workID := insertTestWork(t, s, "热力图作品", "2026-01-01 00:00:00")
	firstID := insertTestRecord(t, s, workID, "2026-03-01", "第一稿")
	secondID := insertTestRecord(t, s, workID, "2026-03-01", "第二稿")
	insertTestRecord(t, s, workID, "2026-03-02", "无图记录")
	otherYearID := insertTestRecord(t, s, workID, "2025-03-01", "其他年份")
	uploadTestImages(t, r, firstID, "one.png", "two.png")
	uploadTestImages(t, r, secondID, "three.png")
	uploadTestImages(t, r, otherYearID, "other.png")

	w := performJSON(r, http.MethodGet, "/api/works/heatmap?year=2026", nil, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("heatmap status = %d, body = %s", w.Code, w.Body.String())
	}
	var response struct {
		Days []struct {
			Date  string `json:"date"`
			Count int    `json:"count"`
		} `json:"days"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Days) != 2 {
		t.Fatalf("heatmap days = %+v, want 2 days", response.Days)
	}
	counts := map[string]int{}
	for _, day := range response.Days {
		counts[day.Date] = day.Count
	}
	if counts["2026-03-01"] != 3 || counts["2026-03-02"] != 0 {
		t.Fatalf("heatmap image counts = %+v", counts)
	}
}

func TestWorkListReturnsAllRecordYears(t *testing.T) {
	s := newWorkTestServer(t)
	r := workTestRouter(s)
	workID := insertTestWork(t, s, "年份作品", "2027-01-01 00:00:00")
	insertTestRecord(t, s, workID, "2024-01-01", "早期")
	insertTestRecord(t, s, workID, "2026-06-01", "中期")
	insertTestRecord(t, s, workID, "2027-01-01", "近期")

	w := performJSON(r, http.MethodGet, "/api/works?year=2027", nil, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("list status = %d, body = %s", w.Code, w.Body.String())
	}
	var response struct {
		List  []gin.H  `json:"list"`
		Years []string `json:"years"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if len(response.List) != 1 {
		t.Fatalf("filtered list = %+v, want one work", response.List)
	}
	if len(response.Years) != 3 || response.Years[0] != "2027" || response.Years[1] != "2026" || response.Years[2] != "2024" {
		t.Fatalf("record years = %+v, want [2027 2026 2024]", response.Years)
	}
}

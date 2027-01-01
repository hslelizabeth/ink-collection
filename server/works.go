package main

import (
	"database/sql"
	"image/jpeg"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/disintegration/imaging"
	"github.com/gin-gonic/gin"
)

type workInput struct {
	Calligrapher string `json:"calligrapher"`
	Script       string `json:"script"`
	Name         string `json:"name"`
	WrittenDate  string `json:"written_date"`
	Version      string `json:"version"`
	Note         string `json:"note"`
}

func (s *Server) findWork(id int64) (*gin.H, error) {
	var calligrapher, script, name, note, created, updated string
	err := s.db.QueryRow(`SELECT calligrapher, script, name, note, created_at, updated_at FROM works WHERE id = ?`, id).
		Scan(&calligrapher, &script, &name, &note, &created, &updated)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &gin.H{"id": id, "calligrapher": calligrapher, "script": script, "name": name, "note": note, "created_at": created, "updated_at": updated}, nil
}

func (s *Server) workList(c *gin.Context) {
	where := []string{"1=1"}
	args := []any{}
	if v := strings.TrimSpace(c.Query("q")); v != "" {
		where = append(where, "(w.name LIKE ? OR w.calligrapher LIKE ? OR w.script LIKE ?)")
		like := "%" + v + "%"
		args = append(args, like, like, like)
	}
	if v := strings.TrimSpace(c.Query("calligrapher")); v != "" {
		where = append(where, "w.calligrapher = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(c.Query("script")); v != "" {
		where = append(where, "w.script = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(c.Query("year")); v != "" {
		where = append(where, "strftime('%Y', wr.written_date) = ?")
		args = append(args, v)
	}
	order := "MAX(wr.written_date) DESC, w.id DESC"
	switch c.Query("sort") {
	case "calligrapher":
		order = "w.calligrapher COLLATE NOCASE ASC, w.name COLLATE NOCASE ASC, w.id DESC"
	case "name":
		order = "w.name COLLATE NOCASE ASC, w.id DESC"
	}
	rows, err := s.db.Query(`SELECT w.id, w.calligrapher, w.script, w.name, w.note, w.created_at, w.updated_at,
		COUNT(wr.id), MIN(wr.written_date), MAX(wr.written_date), cover.filename, cover.thumb
		FROM works w
		LEFT JOIN work_records wr ON wr.work_id = w.id
		LEFT JOIN work_records latest ON latest.id = (
			SELECT wr2.id FROM work_records wr2 WHERE wr2.work_id = w.id ORDER BY wr2.written_date DESC, wr2.id DESC LIMIT 1
		)
		LEFT JOIN work_record_images cover ON cover.id = (
			SELECT wi.id FROM work_record_images wi WHERE wi.record_id = latest.id ORDER BY wi.sort, wi.id LIMIT 1
		)
		WHERE `+strings.Join(where, " AND ")+` GROUP BY w.id ORDER BY `+order, args...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer rows.Close()
	list := []gin.H{}
	for rows.Next() {
		var id, count int64
		var calligrapher, script, name, note, created, updated string
		var first, last, coverFilename, coverThumb sql.NullString
		if err := rows.Scan(&id, &calligrapher, &script, &name, &note, &created, &updated, &count, &first, &last, &coverFilename, &coverThumb); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		coverURL, coverThumbURL := "", ""
		if coverFilename.Valid {
			coverURL = "/uploads/" + coverFilename.String
		}
		if coverThumb.Valid {
			coverThumbURL = "/uploads/thumbs/" + coverThumb.String
		}
		list = append(list, gin.H{"id": id, "calligrapher": calligrapher, "script": script, "name": name,
			"created_at": created, "updated_at": updated, "note": note, "record_count": count,
			"first_date": first.String, "last_date": last.String, "cover_url": coverURL, "cover_thumb_url": coverThumbURL})
	}
	rows.Close()
	yearRows, err := s.db.Query(`SELECT DISTINCT strftime('%Y', written_date) FROM work_records ORDER BY 1 DESC`)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer yearRows.Close()
	years := []string{}
	for yearRows.Next() {
		var year string
		if err := yearRows.Scan(&year); err == nil {
			years = append(years, year)
		}
	}
	c.JSON(http.StatusOK, gin.H{"list": list, "years": years})
}

func (s *Server) workHeatmap(c *gin.Context) {
	year := c.DefaultQuery("year", "")
	where := "1=1"
	args := []any{}
	if year != "" {
		where = "strftime('%Y', wr.written_date) = ?"
		args = append(args, year)
	}
	rows, err := s.db.Query(`SELECT wr.written_date, COUNT(wri.id) FROM work_records wr
		LEFT JOIN work_record_images wri ON wri.record_id = wr.id
		WHERE `+where+` GROUP BY wr.written_date ORDER BY wr.written_date`, args...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer rows.Close()
	list := []gin.H{}
	for rows.Next() {
		var date string
		var count int
		if err := rows.Scan(&date, &count); err == nil {
			list = append(list, gin.H{"date": date, "count": count})
		}
	}
	c.JSON(http.StatusOK, gin.H{"year": year, "days": list})
}

func (s *Server) workDetail(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的 id"})
		return
	}
	work, err := s.findWork(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if work == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "作品不存在"})
		return
	}
	rows, err := s.db.Query(`SELECT id, written_date, version, note, created_at FROM work_records WHERE work_id = ? ORDER BY written_date DESC, id DESC`, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	recordRows := []struct {
		id                           int64
		date, version, note, created string
	}{}
	for rows.Next() {
		var r struct {
			id                           int64
			date, version, note, created string
		}
		if err := rows.Scan(&r.id, &r.date, &r.version, &r.note, &r.created); err == nil {
			recordRows = append(recordRows, r)
		}
	}
	rows.Close()
	records := []gin.H{}
	for _, r := range recordRows {
		imgRows, _ := s.db.Query(`SELECT id, filename, thumb, sort FROM work_record_images WHERE record_id = ? ORDER BY sort, id`, r.id)
		images := []gin.H{}
		if imgRows != nil {
			for imgRows.Next() {
				var iid int64
				var filename, thumb string
				var sort int
				if imgRows.Scan(&iid, &filename, &thumb, &sort) == nil {
					images = append(images, gin.H{"id": iid, "url": "/uploads/" + filename, "thumb_url": "/uploads/thumbs/" + thumb, "sort": sort})
				}
			}
			imgRows.Close()
		}
		records = append(records, gin.H{"id": r.id, "written_date": r.date, "version": r.version, "note": r.note, "created_at": r.created, "images": images})
	}
	(*work)["records"] = records
	c.JSON(http.StatusOK, *work)
}

func (s *Server) uploadWorkRecordImages(c *gin.Context) {
	recordID, err := strconv.ParseInt(c.Param("record_id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的记录 id"})
		return
	}
	var workID int64
	if err := s.db.QueryRow(`SELECT work_id FROM work_records WHERE id = ?`, recordID).Scan(&workID); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "记录不存在"})
		return
	}
	form, err := c.MultipartForm()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "multipart 解析失败"})
		return
	}
	files := form.File["files"]
	if len(files) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "缺少 files 字段"})
		return
	}
	uploadsDir := filepath.Join(s.cfg.DataDir, "uploads")
	thumbsDir := filepath.Join(uploadsDir, "thumbs")
	var maxSort int
	_ = s.db.QueryRow(`SELECT COALESCE(MAX(sort), -1) FROM work_record_images WHERE record_id = ?`, recordID).Scan(&maxSort)
	result := []gin.H{}
	for _, fh := range files {
		if fh.Size > maxUploadSize {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "文件超过 20MB: " + fh.Filename})
			return
		}
		ext := strings.ToLower(filepath.Ext(fh.Filename))
		if !allowedExts[ext] {
			c.JSON(http.StatusBadRequest, gin.H{"error": "仅支持 jpg/png/webp: " + fh.Filename})
			return
		}
		src, e := fh.Open()
		if e != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": e.Error()})
			return
		}
		img, e := imaging.Decode(src, imaging.AutoOrientation(true))
		src.Close()
		if e != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "图片解码失败: " + fh.Filename})
			return
		}
		filename := randomName(ext)
		dst := filepath.Join(uploadsDir, filename)
		if e = c.SaveUploadedFile(fh, dst); e != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": e.Error()})
			return
		}
		thumb := strings.TrimSuffix(filename, ext) + ".jpg"
		t := img
		if t.Bounds().Dx() > 400 {
			t = imaging.Resize(t, 400, 0, imaging.Lanczos)
		}
		if e = imaging.Save(t, filepath.Join(thumbsDir, thumb), imaging.JPEGQuality(jpeg.DefaultQuality)); e != nil {
			os.Remove(dst)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "缩略图生成失败: " + e.Error()})
			return
		}
		maxSort++
		res, e := s.db.Exec(`INSERT INTO work_record_images (record_id, filename, thumb, sort) VALUES (?,?,?,?)`, recordID, filename, thumb, maxSort)
		if e != nil {
			os.Remove(dst)
			os.Remove(filepath.Join(thumbsDir, thumb))
			c.JSON(http.StatusInternalServerError, gin.H{"error": e.Error()})
			return
		}
		imageID, _ := res.LastInsertId()
		result = append(result, gin.H{"id": imageID, "url": "/uploads/" + filename, "thumb_url": "/uploads/thumbs/" + thumb, "sort": maxSort})
	}
	_, _ = s.db.Exec(`UPDATE works SET updated_at = ? WHERE id = ?`, now(), workID)
	c.JSON(http.StatusCreated, result)
}

func (s *Server) setWorkRecordCover(c *gin.Context) {
	recordID, err := strconv.ParseInt(c.Param("record_id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的记录 id"})
		return
	}
	var workID int64
	if err := s.db.QueryRow(`SELECT work_id FROM work_records WHERE id = ?`, recordID).Scan(&workID); err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "记录不存在"})
		return
	} else if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	var body struct {
		ImageID int64 `json:"image_id"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.ImageID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "缺少 image_id"})
		return
	}
	var exists int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM work_record_images WHERE id = ? AND record_id = ?`, body.ImageID, recordID).Scan(&exists); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if exists == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "图片不存在或不属于该记录"})
		return
	}
	if _, err := s.db.Exec(`UPDATE work_record_images SET sort = (SELECT COALESCE(MIN(sort), 0) - 1 FROM work_record_images WHERE record_id = ?) WHERE id = ?`, recordID, body.ImageID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	_, _ = s.db.Exec(`UPDATE works SET updated_at = ? WHERE id = ?`, now(), workID)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) deleteWorkRecordImage(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("image_id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的图片 id"})
		return
	}
	var filename, thumb string
	if err := s.db.QueryRow(`SELECT filename, thumb FROM work_record_images WHERE id = ?`, id).Scan(&filename, &thumb); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "图片不存在"})
		return
	}
	if _, err := s.db.Exec(`DELETE FROM work_record_images WHERE id = ?`, id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	s.removeImageFiles([][2]string{{filename, thumb}})
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) deleteWorkRecord(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("record_id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的记录 id"})
		return
	}
	rows, err := s.db.Query(`SELECT filename, thumb FROM work_record_images WHERE record_id = ?`, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	files := [][2]string{}
	for rows.Next() {
		var f, t string
		if rows.Scan(&f, &t) == nil {
			files = append(files, [2]string{f, t})
		}
	}
	rows.Close()
	var workID int64
	_ = s.db.QueryRow(`SELECT work_id FROM work_records WHERE id = ?`, id).Scan(&workID)
	if _, err := s.db.Exec(`DELETE FROM work_records WHERE id = ?`, id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	s.removeImageFiles(files)
	_, _ = s.db.Exec(`UPDATE works SET updated_at = ? WHERE id = ?`, now(), workID)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) deleteWork(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的作品 id"})
		return
	}
	rows, _ := s.db.Query(`SELECT filename, thumb FROM work_record_images WHERE record_id IN (SELECT id FROM work_records WHERE work_id = ?)`, id)
	files := [][2]string{}
	if rows != nil {
		for rows.Next() {
			var f, t string
			if rows.Scan(&f, &t) == nil {
				files = append(files, [2]string{f, t})
			}
		}
		rows.Close()
	}
	if _, err := s.db.Exec(`DELETE FROM works WHERE id = ?`, id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	s.removeImageFiles(files)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) updateWork(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的作品 id"})
		return
	}
	var in struct {
		Calligrapher string `json:"calligrapher"`
		Script       string `json:"script"`
		Name         string `json:"name"`
		Note         string `json:"note"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式错误"})
		return
	}
	if strings.TrimSpace(in.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "作品名称不能为空"})
		return
	}
	if _, err := s.db.Exec(`UPDATE works SET calligrapher=?, script=?, name=?, note=?, updated_at=? WHERE id=?`, strings.TrimSpace(in.Calligrapher), strings.TrimSpace(in.Script), strings.TrimSpace(in.Name), strings.TrimSpace(in.Note), now(), id); err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "作品更新失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) updateWorkRecord(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("record_id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的记录 id"})
		return
	}
	var workID int64
	if err := s.db.QueryRow(`SELECT work_id FROM work_records WHERE id = ?`, id).Scan(&workID); err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "记录不存在"})
		return
	} else if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	var in workInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式错误"})
		return
	}
	if strings.TrimSpace(in.WrittenDate) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "书写日期不能为空"})
		return
	}
	if _, err := s.db.Exec(`UPDATE work_records SET written_date=?, version=?, note=? WHERE id=?`, strings.TrimSpace(in.WrittenDate), strings.TrimSpace(in.Version), strings.TrimSpace(in.Note), id); err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "该日期和版本记录可能已存在"})
		return
	}
	_, _ = s.db.Exec(`UPDATE works SET updated_at = ? WHERE id = ?`, now(), workID)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) createWorkRecord(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的 id"})
		return
	}
	if work, _ := s.findWork(id); work == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "作品不存在"})
		return
	}
	var in workInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式错误"})
		return
	}
	if strings.TrimSpace(in.WrittenDate) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "书写日期不能为空"})
		return
	}
	// 图片在单独上传接口完成；页面端要求必传，接口保留记录创建契约。
	result, err := s.db.Exec(`INSERT INTO work_records (work_id, written_date, version, note, created_at) VALUES (?,?,?,?,?)`, id, in.WrittenDate, strings.TrimSpace(in.Version), strings.TrimSpace(in.Note), now())
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "该日期和版本记录可能已存在"})
		return
	}
	recordID, _ := result.LastInsertId()
	_, _ = s.db.Exec(`UPDATE works SET updated_at = ? WHERE id = ?`, now(), id)
	c.JSON(http.StatusCreated, gin.H{"id": recordID, "work_id": id})
}

func (s *Server) createWork(c *gin.Context) {
	var in workInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式错误"})
		return
	}
	if strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.WrittenDate) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "作品名称和书写日期不能为空"})
		return
	}
	calligrapher := strings.TrimSpace(in.Calligrapher)
	script := strings.TrimSpace(in.Script)
	name := strings.TrimSpace(in.Name)
	ts := now()
	tx, err := s.db.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	var workID int64
	err = tx.QueryRow(`SELECT id FROM works WHERE calligrapher = ? AND script = ? AND name = ?`, calligrapher, script, name).Scan(&workID)
	if err == sql.ErrNoRows {
		res, e := tx.Exec(`INSERT INTO works (calligrapher, script, name, note, created_at, updated_at) VALUES (?,?,?,?,?,?)`, calligrapher, script, name, strings.TrimSpace(in.Note), ts, ts)
		if e != nil {
			tx.Rollback()
			c.JSON(http.StatusConflict, gin.H{"error": e.Error()})
			return
		}
		workID, _ = res.LastInsertId()
	} else if err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	res, err := tx.Exec(`INSERT INTO work_records (work_id, written_date, version, note, created_at) VALUES (?,?,?,?,?)`, workID, in.WrittenDate, strings.TrimSpace(in.Version), strings.TrimSpace(in.Note), ts)
	if err != nil {
		tx.Rollback()
		c.JSON(http.StatusConflict, gin.H{"error": "该日期和版本记录可能已存在"})
		return
	}
	recordID, _ := res.LastInsertId()
	_, _ = tx.Exec(`UPDATE works SET updated_at = ? WHERE id = ?`, ts, workID)
	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": workID, "record_id": recordID})
}

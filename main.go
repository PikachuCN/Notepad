package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	uploadDir     = "updata"
	maxFileSizeMB = 20
	port          = 3000
)

var (
	safeFileNameRegex = regexp.MustCompile(`[^a-zA-Z0-9]`)
	imageExtensions   = map[string]bool{
		".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true,
	}
	allowedExtensions = map[string]bool{
		".txt": true, ".pdf": true, ".doc": true, ".docx": true,
		".xls": true, ".xlsx": true, ".zip": true, ".rar": true, ".7z": true,
	}
)

func main() {
	// 确保上传目录存在
	if err := os.MkdirAll(uploadDir, 0755); err != nil {
		fmt.Printf("无法创建上传目录: %v\n", err)
		return
	}

	// 路由处理
	http.HandleFunc("/note/", handleGetNote)
	http.HandleFunc("/save", handleSave)
	http.HandleFunc("/upload/paste", handlePasteUpload)
	http.HandleFunc("/upload/file", handleFileUpload)

	// 静态文件服务 - updata 目录
	http.Handle("/updata/", http.StripPrefix("/updata/", http.FileServer(http.Dir(uploadDir))))

	// 静态文件服务 - 根目录 (index.html, assets 等)
	http.HandleFunc("/", handleStaticFiles)

	fmt.Printf("服务器运行在 http://localhost:%d\n", port)
	if err := http.ListenAndServe(fmt.Sprintf(":%d", port), nil); err != nil {
		fmt.Printf("服务器启动失败: %v\n", err)
	}
}

// handleStaticFiles 处理静态文件请求
func handleStaticFiles(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	if path == "/" {
		path = "/index.html"
	}

	filePath := "." + path
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		http.NotFound(w, r)
		return
	}

	http.ServeFile(w, r, filePath)
}

// handleGetNote 获取笔记内容
func handleGetNote(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	noteId := strings.TrimPrefix(r.URL.Path, "/note/")
	if noteId == "" {
		http.Error(w, "Note ID required", http.StatusBadRequest)
		return
	}

	fileName := getSafeFileName(noteId)
	filePath := filepath.Join(uploadDir, fileName)

	content, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		http.Error(w, "Failed to read note", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(content)
}

// handleSave 保存笔记内容
func handleSave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		NoteId  string `json:"noteId"`
		Content string `json:"content"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonResponse(w, map[string]interface{}{"success": false, "error": "Invalid input"})
		return
	}

	if req.NoteId == "" {
		jsonResponse(w, map[string]interface{}{"success": false, "error": "Note ID required"})
		return
	}

	fileName := getSafeFileName(req.NoteId)
	filePath := filepath.Join(uploadDir, fileName)

	if err := os.WriteFile(filePath, []byte(req.Content), 0644); err != nil {
		jsonResponse(w, map[string]interface{}{"success": false, "error": "Failed to save"})
		return
	}

	jsonResponse(w, map[string]interface{}{"success": true})
}

// handlePasteUpload 处理粘贴的图片
func handlePasteUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Image string `json:"image"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonResponse(w, map[string]interface{}{"success": false, "error": "Invalid input"})
		return
	}

	if !strings.HasPrefix(req.Image, "data:image") {
		jsonResponse(w, map[string]interface{}{"success": false, "error": "Invalid image data"})
		return
	}

	// 解析 Base64 数据
	parts := strings.SplitN(req.Image, ",", 2)
	if len(parts) != 2 {
		jsonResponse(w, map[string]interface{}{"success": false, "error": "Invalid image format"})
		return
	}

	// 从 MIME 类型提取扩展名
	ext := ".png" // 默认扩展名
	if strings.Contains(parts[0], "image/jpeg") {
		ext = ".jpg"
	} else if strings.Contains(parts[0], "image/gif") {
		ext = ".gif"
	} else if strings.Contains(parts[0], "image/webp") {
		ext = ".webp"
	}

	imageData, err := base64.StdEncoding.DecodeString(parts[1])
	if err != nil {
		jsonResponse(w, map[string]interface{}{"success": false, "error": "Failed to decode image"})
		return
	}

	fileName := fmt.Sprintf("%d%s", time.Now().UnixMilli(), ext)
	filePath := filepath.Join(uploadDir, fileName)

	if err := os.WriteFile(filePath, imageData, 0644); err != nil {
		jsonResponse(w, map[string]interface{}{"success": false, "error": "Failed to save image"})
		return
	}

	jsonResponse(w, map[string]interface{}{
		"success": true,
		"url":     fmt.Sprintf("%s/%s", uploadDir, fileName),
	})
}

// handleFileUpload 处理文件上传
func handleFileUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// 限制上传大小
	r.Body = http.MaxBytesReader(w, r.Body, int64(maxFileSizeMB*1024*1024))

	if err := r.ParseMultipartForm(int64(maxFileSizeMB * 1024 * 1024)); err != nil {
		jsonResponse(w, map[string]interface{}{
			"success": false,
			"error":   fmt.Sprintf("文件大小不能超过 %dMB", maxFileSizeMB),
		})
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		jsonResponse(w, map[string]interface{}{"success": false, "error": "No file uploaded"})
		return
	}
	defer file.Close()

	originalFileName := header.Filename
	ext := strings.ToLower(filepath.Ext(originalFileName))

	// 检查是否为图片
	if imageExtensions[ext] {
		handleImageFile(w, file, originalFileName, ext)
		return
	}

	// 检查是否为允许的文件类型
	if !allowedExtensions[ext] {
		jsonResponse(w, map[string]interface{}{"success": false, "error": "File type not allowed"})
		return
	}

	// 保存普通文件
	newFileName := fmt.Sprintf("%d%s", time.Now().UnixMilli(), ext)
	filePath := filepath.Join(uploadDir, newFileName)

	content, err := io.ReadAll(file)
	if err != nil {
		jsonResponse(w, map[string]interface{}{"success": false, "error": "Failed to read file"})
		return
	}

	if err := os.WriteFile(filePath, content, 0644); err != nil {
		jsonResponse(w, map[string]interface{}{"success": false, "error": "Failed to save file"})
		return
	}

	jsonResponse(w, map[string]interface{}{
		"success":  true,
		"url":      fmt.Sprintf("%s/%s", uploadDir, newFileName),
		"filename": originalFileName,
	})
}

// handleImageFile 处理上传的图片文件
func handleImageFile(w http.ResponseWriter, file io.Reader, originalFileName, ext string) {
	newFileName := fmt.Sprintf("%d%s", time.Now().UnixMilli(), ext)
	filePath := filepath.Join(uploadDir, newFileName)

	content, err := io.ReadAll(file)
	if err != nil {
		jsonResponse(w, map[string]interface{}{"success": false, "error": "Failed to read image"})
		return
	}

	if err := os.WriteFile(filePath, content, 0644); err != nil {
		jsonResponse(w, map[string]interface{}{"success": false, "error": "Failed to save image"})
		return
	}

	// 返回文件名时去掉扩展名再加上原扩展名
	baseName := strings.TrimSuffix(originalFileName, filepath.Ext(originalFileName))
	jsonResponse(w, map[string]interface{}{
		"success":  true,
		"url":      fmt.Sprintf("%s/%s", uploadDir, newFileName),
		"filename": baseName + ext,
	})
}

// getSafeFileName 获取安全的文件名
func getSafeFileName(id string) string {
	return safeFileNameRegex.ReplaceAllString(id, "") + ".txt"
}

// jsonResponse 发送 JSON 响应
func jsonResponse(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}

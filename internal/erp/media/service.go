package media

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ppl-amehta/selvedge/internal/graph"
)

const (
	// DefaultMaxStorageBytes caps storage at 9 GiB (safety buffer under R2's 10 GB/mo free tier).
	DefaultMaxStorageBytes int64 = 9 * 1024 * 1024 * 1024
	// DefaultMaxMonthlyWrites caps writes at 850k/mo (safety buffer under R2's 1M Class A free tier).
	DefaultMaxMonthlyWrites int64 = 850000
)

var ErrQuotaExceeded = errors.New("r2 free-tier safety quota exceeded")

type QuotaInfo struct {
	UsedBytes          int64   `json:"usedBytes"`
	MaxBytes           int64   `json:"maxBytes"`
	MonthlyWrites      int64   `json:"monthlyWrites"`
	MaxMonthlyWrites   int64   `json:"maxMonthlyWrites"`
	StorageUtilization float64 `json:"storageUtilizationPct"`
	WritesUtilization  float64 `json:"writesUtilizationPct"`
	FreeTierSafe       bool    `json:"freeTierSafe"`
}

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

func quotaLimitsFromEnv() (maxBytes int64, maxWrites int64) {
	maxBytes = DefaultMaxStorageBytes
	if v := strings.TrimSpace(os.Getenv("R2_MAX_STORAGE_BYTES")); v != "" {
		if parsed, err := strconv.ParseInt(v, 10, 64); err == nil && parsed > 0 {
			maxBytes = parsed
		}
	}
	maxWrites = DefaultMaxMonthlyWrites
	if v := strings.TrimSpace(os.Getenv("R2_MAX_MONTHLY_WRITES")); v != "" {
		if parsed, err := strconv.ParseInt(v, 10, 64); err == nil && parsed > 0 {
			maxWrites = parsed
		}
	}
	return maxBytes, maxWrites
}

type rowQuerier interface {
	QueryRow(query string, args ...any) *sql.Row
}

// QuotaStatus reports current tracked R2 media storage and monthly write counts against free-tier ceilings.
func (s *Service) QuotaStatus() (QuotaInfo, error) {
	return s.quotaStatusWith(s.db)
}

func (s *Service) quotaStatusWith(rq rowQuerier) (QuotaInfo, error) {
	maxBytes, maxWrites := quotaLimitsFromEnv()
	now := time.Now().UTC()
	monthStartMs := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).UnixMilli()

	var usedBytes, monthlyWrites int64
	err := rq.QueryRow(`
		SELECT
			COALESCE(SUM(size_bytes), 0),
			COALESCE(SUM(CASE WHEN created_at >= ? THEN 1 ELSE 0 END), 0)
		FROM media_assets
		WHERE storage_mode = 'cloudflare-r2'
	`, monthStartMs).Scan(&usedBytes, &monthlyWrites)
	if err != nil {
		return QuotaInfo{}, err
	}

	return QuotaInfo{
		UsedBytes:          usedBytes,
		MaxBytes:           maxBytes,
		MonthlyWrites:      monthlyWrites,
		MaxMonthlyWrites:   maxWrites,
		StorageUtilization: float64(usedBytes) * 100 / float64(maxBytes),
		WritesUtilization:  float64(monthlyWrites) * 100 / float64(maxWrites),
		FreeTierSafe:       usedBytes < maxBytes && monthlyWrites < maxWrites,
	}, nil
}

// CheckFreeTierQuota rejects new uploads before they can cross Cloudflare R2's free-tier limits.
func (s *Service) CheckFreeTierQuota(incomingBytes int64) error {
	return s.checkFreeTierQuotaWith(s.db, incomingBytes)
}

func (s *Service) checkFreeTierQuotaWith(rq rowQuerier, incomingBytes int64) error {
	if incomingBytes < 0 {
		return fmt.Errorf("%w: invalid negative size %d", ErrQuotaExceeded, incomingBytes)
	}
	q, err := s.quotaStatusWith(rq)
	if err != nil {
		return err
	}
	if incomingBytes > q.MaxBytes || q.UsedBytes > q.MaxBytes-incomingBytes || q.MonthlyWrites >= q.MaxMonthlyWrites {
		return fmt.Errorf("%w: used=%dB + incoming=%dB (limit=%dB), monthly_writes=%d (limit=%d)",
			ErrQuotaExceeded, q.UsedBytes, incomingBytes, q.MaxBytes, q.MonthlyWrites, q.MaxMonthlyWrites)
	}
	return nil
}

type RegisterAssetPayload struct {
	SHA256       string `json:"sha256"`
	DriveFileID  string `json:"driveFileId,omitempty"`
	DrivePath    string `json:"drivePath,omitempty"`
	MimeType     string `json:"mimeType"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	SizeBytes    int64  `json:"sizeBytes"`
	URLOrig      string `json:"urlOrig"`
	URL1200      string `json:"url1200"`
	URL240       string `json:"url240"`
	StorageMode  string `json:"storage"`
	ProductID    string `json:"productId,omitempty"`
	MasterItemID string `json:"masterItemId,omitempty"`
	Gender       string `json:"gender,omitempty"`
	ColorName    string `json:"colorName,omitempty"`
	Angle        string `json:"angle,omitempty"`
	SortOrder    int    `json:"sortOrder,omitempty"`
}

type GalleryItem struct {
	LinkID       string `json:"linkId"`
	AssetID      string `json:"assetId"`
	SHA256       string `json:"sha256"`
	Gender       string `json:"gender"`
	ColorName    string `json:"colorName"`
	Angle        string `json:"angle"`
	SortOrder    int    `json:"sortOrder"`
	MimeType     string `json:"mimeType"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	URLOrig      string `json:"urlOrig"`
	URL1200      string `json:"url1200"`
	URL240       string `json:"url240"`
	StorageMode  string `json:"storage"`
}

// RegisterAsset persists a deduplicated media asset and links it to a product or master item.
func (s *Service) RegisterAsset(p RegisterAssetPayload) (map[string]any, error) {
	sha := strings.TrimSpace(p.SHA256)
	if sha == "" {
		return nil, fmt.Errorf("sha256 is required")
	}
	urlBest := strings.TrimSpace(p.URL1200)
	if urlBest == "" {
		urlBest = strings.TrimSpace(p.URLOrig)
	}
	if urlBest == "" {
		urlBest = strings.TrimSpace(p.URL240)
	}
	if urlBest == "" {
		return nil, fmt.Errorf("at least one asset URL (urlOrig, url1200, or url240) is required")
	}
	mime := strings.TrimSpace(p.MimeType)
	if mime == "" {
		mime = "image/webp"
	}
	storageMode := strings.TrimSpace(p.StorageMode)
	if storageMode == "" {
		storageMode = "cloudflare-r2"
	}
	angle := strings.TrimSpace(strings.ToLower(p.Angle))
	if angle == "" {
		angle = "hero"
	}

	nowMs := graph.NowMs()
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var assetID string
	err = tx.QueryRow("SELECT id FROM media_assets WHERE sha256 = ? LIMIT 1", sha).Scan(&assetID)
	if err == sql.ErrNoRows {
		if qErr := s.checkFreeTierQuotaWith(tx, p.SizeBytes); qErr != nil {
			return nil, qErr
		}
		assetID = "med_" + uuid.New().String()[:10]
		driveID := sql.NullString{String: strings.TrimSpace(p.DriveFileID), Valid: strings.TrimSpace(p.DriveFileID) != ""}
		_, err = tx.Exec(`
			INSERT INTO media_assets (
				id, sha256, drive_file_id, drive_path, mime_type, width, height, size_bytes,
				url_orig, url_1200, url_240, storage_mode, created_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, assetID, sha, driveID, p.DrivePath, mime, p.Width, p.Height, p.SizeBytes,
			p.URLOrig, urlBest, p.URL240, storageMode, nowMs)
		if err != nil {
			return nil, fmt.Errorf("failed to insert media_assets: %w", err)
		}
	} else if err != nil {
		return nil, fmt.Errorf("failed to query media_assets: %w", err)
	}

	var linkID string
	if p.ProductID != "" || p.MasterItemID != "" {
		linkID = "pml_" + uuid.New().String()[:10]
		_, err = tx.Exec(`
			INSERT INTO product_media_links (
				id, media_asset_id, product_id, master_item_id, gender, color_name, angle, sort_order, created_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, linkID, assetID, strings.TrimSpace(p.ProductID), strings.TrimSpace(p.MasterItemID),
			strings.TrimSpace(p.Gender), strings.TrimSpace(p.ColorName), angle, p.SortOrder, nowMs)
		if err != nil {
			return nil, fmt.Errorf("failed to link media asset: %w", err)
		}

		// Mirror into master_product_genders JSON for backward compatibility with existing UI screens
		if strings.TrimSpace(p.ProductID) != "" {
			if err := s.syncProductGenderJSON(tx, strings.TrimSpace(p.ProductID), strings.TrimSpace(p.Gender), strings.TrimSpace(p.ColorName), urlBest); err != nil {
				return nil, err
			}
		}

		// Mirror thumb_url into master_items.meta_json when linked to a Non-Apparel or master item
		if strings.TrimSpace(p.MasterItemID) != "" {
			thumb := strings.TrimSpace(p.URL240)
			if thumb == "" {
				thumb = urlBest
			}
			var rawMeta string
			if err := tx.QueryRow("SELECT coalesce(meta_json, '{}') FROM master_items WHERE id = ?", strings.TrimSpace(p.MasterItemID)).Scan(&rawMeta); err == nil {
				meta := make(map[string]any)
				_ = json.Unmarshal([]byte(rawMeta), &meta)
				if meta == nil {
					meta = make(map[string]any)
				}
				if _, exists := meta["thumb_url"]; !exists || meta["thumb_url"] == "" {
					meta["thumb_url"] = thumb
				}
				if b, mErr := json.Marshal(meta); mErr == nil {
					_, _ = tx.Exec("UPDATE master_items SET meta_json = ? WHERE id = ?", string(b), strings.TrimSpace(p.MasterItemID))
				}
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return map[string]any{
		"success": true,
		"assetId": assetID,
		"linkId":  linkID,
		"sha256":  sha,
		"url1200": urlBest,
		"url240":  p.URL240,
		"storage": storageMode,
	}, nil
}

func (s *Service) syncProductGenderJSON(tx *sql.Tx, productID, gender, colorName, imageURL string) error {
	if gender == "" {
		gender = "Unisex"
	}
	var gID, prodImgsRaw, colorImgsRaw string
	err := tx.QueryRow(`
		SELECT id, coalesce(product_images_json, '[]'), coalesce(color_images_json, '[]')
		FROM master_product_genders
		WHERE product_id = ? AND lower(gender) = lower(?)
		LIMIT 1
	`, productID, gender).Scan(&gID, &prodImgsRaw, &colorImgsRaw)
	if err == sql.ErrNoRows {
		// Fall back to first gender row for the product if exact gender not matched
		err = tx.QueryRow(`
			SELECT id, coalesce(product_images_json, '[]'), coalesce(color_images_json, '[]')
			FROM master_product_genders
			WHERE product_id = ?
			ORDER BY sequence ASC LIMIT 1
		`, productID).Scan(&gID, &prodImgsRaw, &colorImgsRaw)
		if err == sql.ErrNoRows {
			return nil
		}
	}
	if err != nil {
		return err
	}

	if colorName == "" {
		var imgs []string
		_ = json.Unmarshal([]byte(prodImgsRaw), &imgs)
		for _, existing := range imgs {
			if existing == imageURL {
				return nil
			}
		}
		imgs = append(imgs, imageURL)
		b, _ := json.Marshal(imgs)
		_, err = tx.Exec("UPDATE master_product_genders SET product_images_json = ? WHERE id = ?", string(b), gID)
		return err
	}

	var colorEntries []map[string]any
	_ = json.Unmarshal([]byte(colorImgsRaw), &colorEntries)
	found := false
	for _, entry := range colorEntries {
		cn, _ := entry["colorName"].(string)
		if strings.EqualFold(strings.TrimSpace(cn), colorName) {
			found = true
			rawList, _ := entry["images"].([]any)
			var urls []string
			for _, u := range rawList {
				if us, ok := u.(string); ok {
					if us == imageURL {
						return nil
					}
					urls = append(urls, us)
				}
			}
			urls = append(urls, imageURL)
			entry["images"] = urls
			break
		}
	}
	if !found {
		colorEntries = append(colorEntries, map[string]any{
			"colorName": colorName,
			"images":    []string{imageURL},
		})
	}
	b, _ := json.Marshal(colorEntries)
	_, err = tx.Exec("UPDATE master_product_genders SET color_images_json = ? WHERE id = ?", string(b), gID)
	return err
}

// ListProductGallery returns all ordered media assets linked to a product or master item.
func (s *Service) ListProductGallery(idOrMasterID string) ([]GalleryItem, error) {
	clean := strings.TrimSpace(idOrMasterID)
	if clean == "" {
		return []GalleryItem{}, nil
	}
	rows, err := s.db.Query(`
		SELECT
			l.id, a.id, a.sha256, l.gender, l.color_name, l.angle, l.sort_order,
			a.mime_type, a.width, a.height, a.url_orig, a.url_1200, a.url_240, a.storage_mode
		FROM product_media_links l
		JOIN media_assets a ON a.id = l.media_asset_id
		WHERE l.product_id = ? OR l.master_item_id = ?
		ORDER BY l.gender ASC, l.color_name ASC, l.sort_order ASC, l.created_at ASC
	`, clean, clean)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]GalleryItem, 0)
	for rows.Next() {
		var g GalleryItem
		if err := rows.Scan(
			&g.LinkID, &g.AssetID, &g.SHA256, &g.Gender, &g.ColorName, &g.Angle, &g.SortOrder,
			&g.MimeType, &g.Width, &g.Height, &g.URLOrig, &g.URL1200, &g.URL240, &g.StorageMode,
		); err == nil {
			out = append(out, g)
		}
	}
	return out, rows.Err()
}

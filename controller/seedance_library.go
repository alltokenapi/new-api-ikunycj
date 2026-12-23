package controller

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type libraryInput struct {
	ID         string `json:"Id"`
	GroupID    string `json:"GroupId"`
	Name       string `json:"Name"`
	Type       string `json:"AssetType"`
	URL        string `json:"URL"`
	Project    string `json:"ProjectName"`
	MaxResults int    `json:"MaxResults"`
	NextToken  string `json:"NextToken"`
	Filter     struct {
		GroupIDs []string `json:"GroupIds"`
	} `json:"Filter"`
}

func SeedanceLibrary(c *gin.Context) {
	type assetInput struct {
		Group string `json:"group_id"`
		Name  string `json:"name"`
		Type  string `json:"type"`
		URL   string `json:"url"`
	}
	var input assetInput
	action := "ListAssets"
	switch c.Request.Method {
	case http.MethodPost:
		action = "CreateAsset"
		if err := common.UnmarshalBodyReusable(c, &input); err != nil || c.ContentType() != "application/json" {
			writeLibraryError(c, false, http.StatusBadRequest, "invalid_request")
			return
		}
	case http.MethodGet:
		if c.Param("asset_id") != "" {
			action = "GetAsset"
		}
	case http.MethodDelete:
		action = "DeleteAsset"
	}
	runSeedanceLibraryAction(c, action, libraryInput{
		ID: c.Param("asset_id"), GroupID: input.Group, Name: input.Name, Type: input.Type, URL: input.URL,
	}, false)
}

func ArkSeedanceLibrary(c *gin.Context) {
	if c.Query("Version") != "2024-01-01" {
		writeLibraryError(c, true, http.StatusBadRequest, "unsupported_version")
		return
	}
	var input libraryInput
	if err := common.UnmarshalBodyReusable(c, &input); err != nil || c.ContentType() != "application/json" {
		writeLibraryError(c, true, http.StatusBadRequest, "invalid_request")
		return
	}
	if input.Project != "" && input.Project != "default" {
		writeLibraryError(c, true, http.StatusBadRequest, "unsupported_project")
		return
	}
	runSeedanceLibraryAction(c, c.Query("Action"), input, true)
}

func assetRepresentation(asset model.SeedanceLibraryAsset, ark bool) gin.H {
	if ark {
		return gin.H{
			"Id": asset.ID, "GroupId": asset.GroupID, "Name": asset.Name,
			"AssetType": strings.ToUpper(asset.Kind[:1]) + asset.Kind[1:],
			"Status":    "Registered", "ProjectName": "default",
		}
	}
	return gin.H{
		"id": asset.ID, "group_id": asset.GroupID, "name": asset.Name, "type": asset.Kind,
		"status": "registered", "uri": "asset://" + asset.ID, "created_at": asset.CreatedAt,
	}
}

func runSeedanceLibraryAction(c *gin.Context, action string, input libraryInput, ark bool) {
	userID := c.GetInt("id")
	if userID <= 0 {
		writeLibraryError(c, ark, http.StatusUnauthorized, "invalid_user")
		return
	}
	db := model.DB.WithContext(c.Request.Context())
	assets := func() *gorm.DB { return db.Model(&model.SeedanceLibraryAsset{}).Where("user_id = ?", userID) }
	groups := func() *gorm.DB { return db.Model(&model.SeedanceLibraryGroup{}).Where("user_id = ?", userID) }

	var result any
	var err error
	status := http.StatusOK
	switch action {
	case "CreateAsset":
		input.Type = strings.ToLower(input.Type)
		source, parseErr := url.Parse(input.URL)
		if parseErr != nil || source.Scheme != "https" || source.Hostname() == "" || source.User != nil ||
			len(input.URL) > 4096 || utf8.RuneCountInString(input.Name) > 64 ||
			(input.Type != "image" && input.Type != "video" && input.Type != "audio") {
			writeLibraryError(c, ark, http.StatusBadRequest, "invalid_asset")
			return
		}
		if input.GroupID != "" {
			var group model.SeedanceLibraryGroup
			if err := groups().Where("id = ?", input.GroupID).First(&group).Error; err != nil {
				writeLibraryDBError(c, ark, err)
				return
			}
		}
		id, idErr := model.NewSeedanceLibraryID("ast_")
		if idErr != nil {
			writeLibraryDBError(c, ark, idErr)
			return
		}
		asset := model.SeedanceLibraryAsset{
			ID: id, UserID: userID, GroupID: input.GroupID, Name: input.Name, Kind: input.Type, SourceURL: input.URL,
		}
		err = db.Create(&asset).Error
		if ark {
			result = gin.H{"Id": asset.ID}
		} else {
			status, result = http.StatusCreated, assetRepresentation(asset, false)
		}
	case "GetAsset":
		var asset model.SeedanceLibraryAsset
		err = assets().Where("id = ?", input.ID).First(&asset).Error
		if err == nil {
			result = assetRepresentation(asset, ark)
		}
	case "ListAssets":
		var rows []model.SeedanceLibraryAsset
		query := assets()
		if group := c.Query("group_id"); !ark && group != "" {
			query = query.Where("group_id = ?", group)
		}
		if ark && len(input.Filter.GroupIDs) > 0 {
			query = query.Where("group_id IN ?", input.Filter.GroupIDs)
		}
		query, limit := libraryPage(c, query, input, ark)
		err = query.Find(&rows).Error
		var next string
		if len(rows) > limit {
			rows = rows[:limit]
			next = rows[limit-1].ID
		}
		items := make([]gin.H, 0, len(rows))
		for _, row := range rows {
			items = append(items, assetRepresentation(row, ark))
		}
		if ark {
			result = arkLibraryPage(items, next)
		} else {
			result = gin.H{"data": items}
		}
	case "DeleteAsset":
		removed := assets().Where("id = ?", input.ID).Delete(&model.SeedanceLibraryAsset{})
		err = removed.Error
		if err == nil && removed.RowsAffected == 0 {
			err = gorm.ErrRecordNotFound
		}
		status, result = http.StatusNoContent, gin.H{}
	case "CreateAssetGroup":
		if strings.TrimSpace(input.Name) == "" || utf8.RuneCountInString(input.Name) > 64 {
			writeLibraryError(c, ark, http.StatusBadRequest, "invalid_asset_group")
			return
		}
		id, idErr := model.NewSeedanceLibraryID("grp_")
		if idErr != nil {
			writeLibraryDBError(c, ark, idErr)
			return
		}
		err = db.Create(&model.SeedanceLibraryGroup{ID: id, UserID: userID, Name: input.Name}).Error
		result = gin.H{"Id": id}
	case "GetAssetGroup":
		var group model.SeedanceLibraryGroup
		err = groups().Where("id = ?", input.ID).First(&group).Error
		result = gin.H{"Id": group.ID, "Name": group.Name, "ProjectName": "default"}
	case "ListAssetGroups":
		var rows []model.SeedanceLibraryGroup
		query := groups()
		if len(input.Filter.GroupIDs) > 0 {
			query = query.Where("id IN ?", input.Filter.GroupIDs)
		}
		query, limit := libraryPage(c, query, input, true)
		err = query.Find(&rows).Error
		var next string
		if len(rows) > limit {
			rows = rows[:limit]
			next = rows[limit-1].ID
		}
		items := make([]gin.H, 0, len(rows))
		for _, group := range rows {
			items = append(items, gin.H{"Id": group.ID, "Name": group.Name, "ProjectName": "default"})
		}
		result = arkLibraryPage(items, next)
	default:
		writeLibraryError(c, ark, http.StatusBadRequest, "unsupported_action")
		return
	}
	if err != nil {
		writeLibraryDBError(c, ark, err)
		return
	}
	if ark {
		c.JSON(http.StatusOK, gin.H{"Result": result, "ResponseMetadata": gin.H{"Action": action, "Version": "2024-01-01"}})
	} else if status == http.StatusNoContent {
		c.Status(status)
	} else {
		c.JSON(status, result)
	}
}

func libraryPage(c *gin.Context, query *gorm.DB, input libraryInput, ark bool) (*gorm.DB, int) {
	query = query.Order("id")
	if !ark {
		offset, _ := strconv.Atoi(c.Query("offset"))
		return query.Offset(min(max(offset, 0), 10000)).Limit(100), 100
	}
	limit := 100
	if input.MaxResults > 0 {
		limit = min(input.MaxResults, 100)
	}
	if input.NextToken != "" {
		query = query.Where("id > ?", input.NextToken)
	}
	return query.Limit(limit + 1), limit
}

func arkLibraryPage(items []gin.H, next string) gin.H {
	page := gin.H{"Items": items}
	if next != "" {
		page["NextToken"] = next
	}
	return page
}

func writeLibraryDBError(c *gin.Context, ark bool, err error) {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		writeLibraryError(c, ark, http.StatusNotFound, "asset_not_found")
	} else {
		writeLibraryError(c, ark, http.StatusInternalServerError, "asset_library_unavailable")
	}
}

func writeLibraryError(c *gin.Context, ark bool, status int, code string) {
	if ark {
		c.JSON(status, gin.H{"ResponseMetadata": gin.H{"Error": gin.H{"Code": code, "Message": code}}})
	} else {
		c.JSON(status, gin.H{"error": gin.H{"code": code, "message": code}})
	}
}

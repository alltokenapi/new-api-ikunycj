package controller

import (
	"net/http"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

func ArkSeedanceTaskFetch(c *gin.Context) {
	task, exists, err := model.GetByTaskId(c.GetInt("id"), c.Param("task_id"))
	if err != nil {
		writeArkVideoError(c, http.StatusInternalServerError, "task_lookup_failed", "could not read task")
		return
	}
	if !exists || task.Action != constant.TaskActionImageToVideo || !constant.IsSeedanceModelName(task.Properties.OriginModelName) {
		writeArkVideoError(c, http.StatusNotFound, "task_not_found", "task not found")
		return
	}

	channelType, err := strconv.Atoi(string(task.Platform))
	if err != nil || !constant.IsSeedanceTaskChannel(channelType) {
		writeArkVideoError(c, http.StatusNotFound, "task_not_found", "task not found")
		return
	}

	body := gin.H{
		"id": task.TaskID, "model": task.Properties.OriginModelName,
		"created_at": task.CreatedAt, "updated_at": task.UpdatedAt, "status": "queued",
	}
	switch task.Status {
	case model.TaskStatusInProgress:
		body["status"] = "running"
	case model.TaskStatusSuccess:
		body["status"] = "succeeded"
		if direct := task.PublicVideoURL(); direct != "" {
			body["content"] = gin.H{"video_url": direct}
		}
		// Only forward documented, observed usage. Some queues do not report tokens.
		type usage struct {
			Completion *int `json:"completion_tokens,omitempty"`
			Total      *int `json:"total_tokens,omitempty"`
		}
		var data struct {
			Usage  *usage `json:"usage"`
			Result struct {
				Usage *usage `json:"usage"`
			} `json:"result"`
		}
		if common.Unmarshal(task.Data, &data) == nil {
			if data.Usage != nil {
				body["usage"] = data.Usage
			} else if data.Result.Usage != nil {
				body["usage"] = data.Result.Usage
			}
		}
	case model.TaskStatusFailure:
		body["status"] = "failed"
		body["error"] = gin.H{"code": "task_failed", "message": task.FailReason}
	}
	c.JSON(http.StatusOK, body)
}

func writeArkVideoError(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{"error": gin.H{"code": code, "message": message}})
}

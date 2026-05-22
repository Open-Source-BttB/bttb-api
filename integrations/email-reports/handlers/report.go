package handlers

import (
	"bttb/db"
	emailreports "bttb/integrations/email-reports"
	"bttb/models"
	"database/sql"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func GetCampaignReport(c *gin.Context) {
	emailID, from, to, err := resolveReportWindow(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if _, err := models.GetEmailByID(c.Request.Context(), emailID); err != nil {
		if err == sql.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "Email not found"})
			return
		}
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}

	report, err := emailreports.GetCampaignReport(c.Request.Context(), emailID, from, to)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, report)
}

func ListRunReports(c *gin.Context) {
	emailID, from, to, err := resolveReportWindow(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	runs, err := emailreports.ListRunReports(c.Request.Context(), emailID, from, to)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, runs)
}

func ListRecipientStats(c *gin.Context) {
	emailID, from, to, err := resolveReportWindow(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	page, _ := strconv.Atoi(strings.TrimSpace(c.Query("page")))
	if page < 1 {
		page = 1
	}
	pageResult, err := emailreports.ListRecipientStats(
		c.Request.Context(),
		emailID,
		from,
		to,
		c.Query("filter"),
		c.Query("search"),
		page,
		100,
	)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, pageResult)
}

func ListLinkStats(c *gin.Context) {
	emailID, from, to, err := resolveReportWindow(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	stats, err := emailreports.ListLinkStats(c.Request.Context(), emailID, from, to)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, stats)
}

func ListRecipientLinkStats(c *gin.Context) {
	emailID := c.Param("id")
	sendID, err := strconv.ParseInt(strings.TrimSpace(c.Param("sendId")), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid sendId"})
		return
	}
	stats, err := emailreports.ListRecipientLinkStats(c.Request.Context(), emailID, sendID)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, stats)
}

func DownloadRecipientCSV(c *gin.Context) {
	emailID, from, to, err := resolveReportWindow(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	data, err := emailreports.ExportRecipientCSV(c.Request.Context(), emailID, from, to)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	filename := fmt.Sprintf("email-report-%s.csv", emailID)
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	c.Data(http.StatusOK, "text/csv; charset=utf-8", data)
}

func resolveReportWindow(c *gin.Context) (string, time.Time, time.Time, error) {
	emailID := c.Param("id")
	now := time.Now().UTC()
	from := now.Add(-30 * 24 * time.Hour)
	to := now

	if raw := strings.TrimSpace(c.Query("from")); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return "", time.Time{}, time.Time{}, fmt.Errorf("invalid from")
		}
		from = parsed.UTC()
	}
	if raw := strings.TrimSpace(c.Query("to")); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return "", time.Time{}, time.Time{}, fmt.Errorf("invalid to")
		}
		to = parsed.UTC()
	}
	if runID := strings.TrimSpace(c.Query("runId")); runID != "" {
		fireAt, err := lookupRunFireAt(c, emailID, runID)
		if err != nil {
			return "", time.Time{}, time.Time{}, err
		}
		from = fireAt
		to = fireAt
	}
	return emailID, from, to, nil
}

func lookupRunFireAt(c *gin.Context, emailID string, runID string) (time.Time, error) {
	runIDInt, err := strconv.ParseInt(strings.TrimSpace(runID), 10, 64)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid runId")
	}
	row := db.DB.QueryRowContext(c.Request.Context(), `
		SELECT fire_at
		FROM email_schedule_runs
		WHERE id = $1 AND email_id = $2
		LIMIT 1
	`, runIDInt, emailID)
	var fireAt time.Time
	if err := row.Scan(&fireAt); err != nil {
		if err == sql.ErrNoRows {
			return time.Time{}, fmt.Errorf("run not found")
		}
		return time.Time{}, err
	}
	return fireAt.UTC(), nil
}

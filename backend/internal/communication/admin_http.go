package communication

import (
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/mongo"
	"net/http"
)

type AdminHandler struct{ adminService *AnnouncementService }

func NewAdminHandler(db *mongo.Database) *AdminHandler {
	return &AdminHandler{adminService: NewAnnouncementService(db)}
}
func (ac *AdminHandler) SendAnnouncement(c *gin.Context) {
	var req struct {
		Subject string `json:"subject" binding:"required"`
		Message string `json:"message" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Missing or invalid subject/message"})
		return
	}
	if req.Subject == "" || req.Message == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Both subject and message are required"})
		return
	}
	err := ac.adminService.SendAnnouncement(req.Subject, req.Message, nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to send announcement", "details": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Announcement sent to all students and TPOs"})
}

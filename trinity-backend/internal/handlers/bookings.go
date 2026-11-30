package handlers

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"

	"github.com/gin-gonic/gin"
	"github.com/johnman136/Trinity/trinity-backend/internal/db"
	emailservice "github.com/johnman136/Trinity/trinity-backend/internal/email"
	"github.com/johnman136/Trinity/trinity-backend/internal/models"
	"github.com/johnman136/Trinity/trinity-backend/internal/repository"
)

func ListUserBookings(c *gin.Context) {
	userID := c.GetString("user_id")
	if strings.TrimSpace(userID) == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}
	if db.DB == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Booking service unavailable"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	bookings, err := repository.NewBookingRepository().ListByUserID(ctx, userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load bookings"})
		return
	}
	c.JSON(http.StatusOK, bookings)
}

func DeleteUserBooking(c *gin.Context) {
	userID := c.GetString("user_id")
	if strings.TrimSpace(userID) == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}
	if db.DB == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Booking service unavailable"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	deleted, err := repository.NewBookingRepository().DeleteByUserID(ctx, c.Param("id"), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete booking"})
		return
	}
	if !deleted {
		c.JSON(http.StatusNotFound, gin.H{"error": "Booking not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Booking deleted successfully"})
}

func ListRoomBookings(c *gin.Context) {
	if db.DB == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Booking service unavailable"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	bookings, err := repository.NewBookingRepository().List(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load bookings"})
		return
	}
	c.JSON(http.StatusOK, bookings)
}

func ListCalendarEvents(c *gin.Context) {
	if db.DB == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Booking service unavailable"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	rooms := make([]string, 0)
	for _, room := range strings.Split(c.Query("rooms"), ",") {
		if room = strings.TrimSpace(room); room != "" {
			rooms = append(rooms, room)
		}
	}

	events, err := repository.NewBookingRepository().ListCalendarEvents(ctx, rooms)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load calendar events"})
		return
	}
	c.JSON(http.StatusOK, events)
}

func UpdateRoomBookingStatus(c *gin.Context) {
	var request models.UpdateRoomBookingRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid booking status"})
		return
	}
	request.DenialReason = strings.TrimSpace(request.DenialReason)
	if request.Status == "denied" && request.DenialReason == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "A denial reason is required"})
		return
	}
	if db.DB == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Booking service unavailable"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()

	bookingRepo := repository.NewBookingRepository()
	booking, err := bookingRepo.UpdateStatus(
		ctx, c.Param("id"), request.Status, request.DenialReason,
	)
	if err != nil {
		if errors.Is(err, repository.ErrBookingOrderConflict) {
			c.JSON(http.StatusConflict, gin.H{
				"error": "An earlier overlapping booking request must be reviewed first (first-come, first-served).",
			})
			return
		}
		if errors.Is(err, repository.ErrBookingConflict) {
			c.JSON(http.StatusConflict, gin.H{
				"error": "An overlapping booking has already been approved for this room and time.",
			})
			return
		}
		if err.Error() == "booking not found" {
			c.JSON(http.StatusNotFound, gin.H{"error": "Booking not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update booking"})
		return
	}
	if err := sendBookingStatusEmail(ctx, bookingRepo, booking, request.DenialReason, c.GetString("email")); err != nil {
		log.Printf("booking %s status updated but requester email failed: %v", booking.ID, err)
		booking.NotificationError = "Booking status was updated, but the requester email could not be sent."
	}
	c.JSON(http.StatusOK, booking)
}

func sendBookingStatusEmail(
	ctx context.Context,
	bookingRepo *repository.BookingRepository,
	booking *models.RoomBooking,
	denialReason, replyTo string,
) error {
	applicantName, applicantEmail, err := bookingRepo.GetApplicantContact(ctx, booking.ID)
	if err != nil {
		return err
	}

	startTime, endTime, found := strings.Cut(booking.Time, " - ")
	if !found {
		return fmt.Errorf("booking %s has an invalid time range", booking.ID)
	}

	adminReply := "Your booking request is pending review."
	switch booking.Status {
	case "approved":
		adminReply = "Your booking request has been approved."
	case "denied":
		adminReply = denialReason
	}
	date := booking.Date
	if booking.EndDate != "" && booking.EndDate != booking.Date {
		date += " - " + booking.EndDate
	}

	caser := cases.Title(language.English)

	data := emailservice.BookingEmailData{
		Subject:          fmt.Sprintf("Booking update - %s", booking.ID),
		ApplicantName:    applicantName,
		ApplicantEmail:   applicantEmail,
		BookingReference: booking.ID,
		BookingStatus:    caser.String(booking.Status),
		Venue:            formatBookingVenue(booking.Room),
		BookingDate:      date,
		StartTime:        strings.TrimSpace(startTime),
		EndTime:          strings.TrimSpace(endTime),
		AdminReply:       adminReply,
	}
	message, err := emailservice.RenderBookingStatusEmail(data, "booking_status")
	if err != nil {
		return err
	}
	return emailservice.NewSender().SendHTML(
		ctx, applicantEmail, replyTo, "Trinity Administration", data.Subject, message,
	)
}

func formatBookingVenue(value string) string {
	venueNamesByID := map[string]string{
		"Park": "Parking Lot",
		"CN":   "Canteen",
		"M":    "St. Mary",
		"n":    "St. Mary",
		"H1":   "Hall 1",
		"H2":   "Hall 2",
		"T":    "Toilet",
		"SCT":  "Sanctuary",
		"PH":   "Parish House",
		"1":    "Room 1",
		"2":    "Room 2",
		"3":    "Room 3",
		"4":    "Room 4",
		"5":    "Room 5",
		"6":    "Room 6",
		"7":    "Room 7",
		"8":    "Room 8",
		"9":    "Room 9",
		"10":   "Room 10",
		"11":   "Room 11",
		"12":   "Room 12",
	}

	venues := strings.Split(value, ",")
	for i, venueID := range venues {
		venueID = strings.TrimSpace(venueID)
		if fullName, ok := venueNamesByID[venueID]; ok {
			venues[i] = fullName
		} else {
			venues[i] = venueID
		}
	}
	return strings.Join(venues, ", ")
}

// CreateBooking handles the user-facing booking submission endpoint.
func CreateBooking(c *gin.Context) {
	var payload models.CreateBookingRequest
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	payload.Normalize()
	if err := payload.Validate(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if db.DB == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database is not initialized"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()

	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required to create a booking"})
		return
	}
	userIDStr, ok := userID.(string)
	if !ok || strings.TrimSpace(userIDStr) == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Valid user session required to create a booking"})
		return
	}

	booking, err := repository.NewBookingRepository().CreateBooking(ctx, userIDStr, payload)
	if errors.Is(err, repository.ErrBookingConflict) {
		c.JSON(http.StatusConflict, gin.H{
			"error": "One or more selected rooms are already booked during this time",
		})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create booking"})
		return
	}

	notificationError := ""
	if err := sendBookingReceivedEmail(ctx, booking, c.GetString("email")); err != nil {
		log.Printf("booking %s was created but confirmation email failed: %v", booking.ID, err)
		notificationError = "Booking was submitted, but the confirmation email could not be sent."
	}

	response := gin.H{
		"message":    "Booking created successfully",
		"booking_id": booking.ID,
		"data": gin.H{
			"name":        strings.TrimSpace(payload.Name),
			"phone":       strings.TrimSpace(payload.Phone),
			"pax":         payload.Pax,
			"room":        payload.Room,
			"department":  strings.TrimSpace(payload.Department),
			"description": strings.TrimSpace(payload.Description),
			"start_on":    payload.StartOn.UTC(),
			"end_on":      payload.EndOn.UTC(),
		},
	}
	if notificationError != "" {
		response["notification_error"] = notificationError
	}
	c.JSON(http.StatusCreated, response)
}

func sendBookingReceivedEmail(
	ctx context.Context,
	booking *models.RoomBooking,
	applicantEmail string,
) error {
	startTime, endTime, found := strings.Cut(booking.Time, " - ")
	if !found {
		return fmt.Errorf("booking %s has an invalid time range", booking.ID)
	}

	date := booking.Date
	if booking.EndDate != "" && booking.EndDate != booking.Date {
		date += " - " + booking.EndDate
	}
	data := emailservice.BookingEmailData{
		Subject:          fmt.Sprintf("Booking received - %s", booking.ID),
		ApplicantName:    booking.Requester,
		ApplicantEmail:   applicantEmail,
		BookingReference: booking.ID,
		BookingStatus:    "Pending",
		Venue:            formatBookingVenue(booking.Room),
		BookingDate:      date,
		StartTime:        strings.TrimSpace(startTime),
		EndTime:          strings.TrimSpace(endTime),
	}
	message, err := emailservice.RenderBookingStatusEmail(data, "received")
	if err != nil {
		return err
	}
	return emailservice.NewSender().SendHTML(
		ctx, applicantEmail, "", "", data.Subject, message,
	)
}

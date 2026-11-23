package models

import (
	"errors"
	"regexp"
	"strings"
	"time"
)

type RoomBooking struct {
	ID                string `json:"id"`
	Requester         string `json:"requester"`
	Ministry          string `json:"ministry"`
	Room              string `json:"room"`
	Date              string `json:"date"`
	EndDate           string `json:"end_date,omitempty"`
	Time              string `json:"time"`
	Purpose           string `json:"purpose"`
	Participants      int    `json:"participants"`
	Status            string `json:"status"`
	DenialReason      string `json:"denial_reason,omitempty"`
	NotificationError string `json:"notification_error,omitempty"`
}

type CalendarEvent struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	StartTime   time.Time `json:"start_time"`
	EndTime     time.Time `json:"end_time"`
	Status      string    `json:"status"`
	Location    string    `json:"location"`
	Description string    `json:"description"`
}

type UpdateRoomBookingRequest struct {
	Status       string `json:"status" binding:"required,oneof=pending approved denied"`
	DenialReason string `json:"denial_reason"`
}

type CreateBookingRequest struct {
	Name        string    `json:"name" binding:"required"`
	Phone       string    `json:"phone" binding:"required"`
	Pax         int       `json:"pax" binding:"required"`
	Room        []string  `json:"room" binding:"required"`
	Department  string    `json:"department"`
	Depratment  string    `json:"depratment,omitempty"`
	Description string    `json:"description" binding:"required"`
	StartOn     time.Time `json:"start_on"`
	StratOn     time.Time `json:"strat_on,omitempty"`
	EndOn       time.Time `json:"end_on" binding:"required"`
}

func (r *CreateBookingRequest) Normalize() {
	if strings.TrimSpace(r.Department) == "" {
		r.Department = strings.TrimSpace(r.Depratment)
	}
	if r.StartOn.IsZero() && !r.StratOn.IsZero() {
		r.StartOn = r.StratOn
	}
}

func (r *CreateBookingRequest) Validate() error {
	if strings.TrimSpace(r.Name) == "" {
		return errors.New("name is required")
	}
	if strings.TrimSpace(r.Phone) == "" {
		return errors.New("phone is required")
	}
	phoneRegex := regexp.MustCompile(`^[\+]?[(]?[0-9]{1,4}[)]?[-\s\.\/0-9]*$`)
	if !phoneRegex.MatchString(strings.TrimSpace(r.Phone)) {
		return errors.New("phone number is invalid")
	}
	if r.Pax <= 0 {
		return errors.New("pax must be greater than 0")
	}
	if len(r.Room) == 0 {
		return errors.New("room is required")
	}
	for _, room := range r.Room {
		if strings.TrimSpace(room) == "" {
			return errors.New("room values cannot be empty")
		}
	}
	if strings.TrimSpace(r.Department) == "" {
		return errors.New("department is required")
	}
	if strings.TrimSpace(r.Description) == "" {
		return errors.New("description is required")
	}
	if r.StartOn.IsZero() {
		return errors.New("start_on is required")
	}
	if r.EndOn.IsZero() {
		return errors.New("end_on is required")
	}
	if !r.EndOn.After(r.StartOn) {
		return errors.New("end_on must be after start_on")
	}
	return nil
}

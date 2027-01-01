// internal/handler/send_guard.go
package handler

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"charon/internal/helper"
	"charon/internal/model"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
)

// slowSendTimeout is the time for the upload, the typing delay and the send. The
// outbox worker waits five minutes for the whole request.
const slowSendTimeout = 4 * time.Minute

// allowSlowSend gives the answer of a send more time than the WriteTimeout of the
// server. Without it the client gets no answer for a message that was delivered,
// and can send it again.
func allowSlowSend(c echo.Context) {
	deadline := time.Now().Add(slowSendTimeout)
	if err := http.NewResponseController(c.Response()).SetWriteDeadline(deadline); err != nil {
		log.Printf("Could not extend the time for the answer of a send: %v", err)
	}
}

// uploadTimeout is the time for a file to arrive. A document of 100 MB needs it
// at 1.5 Mbit/s.
const uploadTimeout = 10 * time.Minute

// receiveUpload reads the form of a media upload. A file may need longer than the
// ReadTimeout of the server. Call it before c.FormValue, which hides why a form
// could not be read. The result is a written ErrorResponse for the caller to
// propagate.
func receiveUpload(c echo.Context) error {
	deadline := time.Now().Add(uploadTimeout)
	control := http.NewResponseController(c.Response())
	// The answer follows the upload, so its time must not end before.
	if err := errors.Join(control.SetReadDeadline(deadline), control.SetWriteDeadline(deadline.Add(time.Minute))); err != nil {
		log.Printf("Could not extend the time for an upload: %v", err)
	}

	_, err := c.MultipartForm()
	if err == nil || errors.Is(err, http.ErrNotMultipart) {
		return nil // Without a form the handler reports the first missing field.
	}
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return ErrorResponse(c, 400, "The upload took too long", "UPLOAD_TIMEOUT", err.Error())
	}
	if refused, ok := errors.AsType[*echo.HTTPError](err); ok && refused.Code == http.StatusRequestEntityTooLarge {
		return ErrorResponse(c, refused.Code, "The upload is too large", "FILE_TOO_LARGE", err.Error())
	}
	return ErrorResponse(c, 400, "The upload is incomplete or not readable", "UPLOAD_INCOMPLETE", err.Error())
}

// resolveSenderInstance maps a sender phone number to its active instance and
// verifies the caller may use it. The second result is a written ErrorResponse
// for the caller to propagate.
func resolveSenderInstance(c echo.Context, phoneNumber string) (*model.Instance, error) {
	inst, err := model.GetActiveInstanceByPhoneNumber(phoneNumber)
	if err != nil {
		if errors.Is(err, model.ErrNoActiveInstance) {
			return nil, ErrorResponse(c, 404, "No active instance for this phone number", "NO_ACTIVE_INSTANCE", "Please login / scan QR for this number")
		}
		return nil, ErrorResponse(c, 500, "Failed to get instance for this phone number", "DB_ERROR", err.Error())
	}

	userClaims, _ := c.Get("user_claims").(*service.Claims)
	if userClaims != nil && userClaims.Role != "admin" {
		_, err := model.CheckUserInstancePermission(userClaims.UserID, inst.InstanceID)
		if errors.Is(err, model.ErrNoPermission) {
			return nil, ErrorResponse(c, 403, "Insufficient permission to use this phone number", "FORBIDDEN", "")
		}
		if err != nil {
			return nil, ErrorResponse(c, 500, "Failed to check the permission for this phone number", "DB_ERROR", err.Error())
		}
	}

	return inst, nil
}

// resolveRecipient normalizes a destination number and confirms it is on
// WhatsApp. The check is skipped when SKIP_WHATSAPP_REGISTRATION_CHECK is set.
// The second result is a written ErrorResponse for the caller to propagate.
func resolveRecipient(c echo.Context, session *model.Session, to string) (types.JID, error) {
	recipient, err := helper.FormatPhoneNumber(to)
	if err != nil {
		return types.JID{}, ErrorResponse(c, 400, "Invalid phone number", "INVALID_PHONE", err.Error())
	}

	if helper.SkipWhatsAppRegistrationCheck() {
		return recipient, nil
	}

	isRegistered, err := session.Client.IsOnWhatsApp(context.Background(), []string{recipient.User})
	if err != nil {
		return types.JID{}, ErrorResponse(c, 500, "Failed to verify phone number", "VERIFICATION_FAILED", err.Error())
	}
	if len(isRegistered) == 0 || !isRegistered[0].IsIn {
		return types.JID{}, ErrorResponse(c, 400, "Phone number is not registered on WhatsApp", "PHONE_NOT_REGISTERED",
			"Please check the number or ask recipient to install WhatsApp")
	}

	return recipient, nil
}

// toWhatsmeowMediaType maps the project's media type names onto whatsmeow's.
// Anything unrecognised is uploaded as a document.
func toWhatsmeowMediaType(mediaType string) whatsmeow.MediaType {
	switch mediaType {
	case "image":
		return whatsmeow.MediaImage
	case "video":
		return whatsmeow.MediaVideo
	case "audio":
		return whatsmeow.MediaAudio
	default:
		return whatsmeow.MediaDocument
	}
}

// readUploadedMedia reads the "file" form field under the size cap for its
// media type, then re-detects the type from the content's magic bytes so a
// spoofed extension cannot bypass the cap. The last result is a written
// ErrorResponse for the caller to propagate.
func readUploadedMedia(c echo.Context) (fileData []byte, mediaType string, filename string, errResp error) {
	file, err := c.FormFile("file")
	if err != nil {
		return nil, "", "", ErrorResponse(c, 400, "File is required", "FILE_REQUIRED", err.Error())
	}

	// Type from the filename; re-verified against the content below.
	mediaType = helper.DetectMediaType(file.Filename)

	maxSize := getMaxFileSize(mediaType)
	fileData, err = readMultipartUpload(file, maxSize)
	if err != nil {
		return nil, "", "", ErrorResponse(c, 400, "File too large or unreadable", "FILE_TOO_LARGE",
			fmt.Sprintf("Type: %s, Max: %d bytes, Error: %v", mediaType, maxSize, err))
	}

	sniffedType := helper.DetectMediaTypeFromBytes(fileData)
	if sniffedType != mediaType {
		sniffedMax := getMaxFileSize(sniffedType)
		if len(fileData) > sniffedMax {
			return nil, "", "", ErrorResponse(c, 400, "File too large for detected media type", "FILE_TOO_LARGE",
				fmt.Sprintf("Detected: %s, Max: %d bytes, Got: %d", sniffedType, sniffedMax, len(fileData)))
		}
		mediaType = sniffedType
	}

	return fileData, mediaType, file.Filename, nil
}

// reserveMedia starts the memory reservation of a request that downloads a file. The
// caller releases it after the send.
func reserveMedia(c echo.Context) *helper.MediaReservation {
	var userID int64
	if claims := getClaims(c); claims != nil {
		userID = claims.UserID
	}
	return helper.ReserveMedia(userID)
}

// downloadError answers a request whose file could not be downloaded. The outbox
// worker puts a message back into the queue after a 503.
func downloadError(c echo.Context, err error) error {
	if unusable, ok := errors.AsType[*helper.MediaURLError](err); ok {
		return ErrorResponse(c, 400, unusable.Reason, "DOWNLOAD_FAILED", err.Error())
	}
	switch {
	case errors.Is(err, helper.ErrMediaBusy):
		return ErrorResponse(c, 503, "Too many files are being sent. Try again later", "MEDIA_BUSY", err.Error())
	case errors.Is(err, helper.ErrFileTooLarge):
		return ErrorResponse(c, 400, "File too large", "FILE_TOO_LARGE", err.Error())
	default:
		return ErrorResponse(c, 500, "Failed to download file", "DOWNLOAD_FAILED", err.Error())
	}
}

// downloadRemoteMedia fetches a media URL and resolves its type, preferring the
// caller's declared type over the one detected from the filename. The last
// result is a written ErrorResponse for the caller to propagate.
func downloadRemoteMedia(c echo.Context, reservation *helper.MediaReservation, mediaURL, declaredType string) (fileData []byte, mediaType string, filename string, errResp error) {
	limit := func(name string) int {
		return getMaxFileSize(cmp.Or(declaredType, helper.DetectMediaType(name)))
	}
	fileData, filename, err := helper.DownloadFile(c.Request().Context(), mediaURL, limit, reservation)
	if err != nil {
		return nil, "", "", downloadError(c, err)
	}

	mediaType = declaredType
	if mediaType == "" {
		mediaType = helper.DetectMediaType(filename)
	}

	maxSize := getMaxFileSize(mediaType)
	if len(fileData) > maxSize {
		return nil, "", "", ErrorResponse(c, 400, "File too large", "FILE_TOO_LARGE",
			fmt.Sprintf("File size: %d bytes, Max allowed: %d bytes (%s)", len(fileData), maxSize, mediaType))
	}

	return fileData, mediaType, filename, nil
}

// uploadAndSendMedia uploads the payload to WhatsApp and sends it to recipient
// with the project's typing delay applied. The last result is a written
// ErrorResponse for the caller to propagate.
func uploadAndSendMedia(c echo.Context, session *model.Session, recipient types.JID,
	fileData []byte, mediaType, filename, caption string) (*whatsmeow.SendResponse, error) {

	allowSlowSend(c)
	uploaded, err := session.Client.Upload(context.Background(), fileData, toWhatsmeowMediaType(mediaType))
	if err != nil {
		return nil, ErrorResponse(c, 500, "Failed to upload media", "UPLOAD_FAILED",
			fmt.Sprintf("File: %s, Size: %d bytes, Type: %s, Error: %v", filename, len(fileData), mediaType, err))
	}

	helper.ApplyTypingDelay(session.Client, recipient, len(caption), 0)

	messages := helper.CreateMediaMessages(uploaded, caption, filename, mediaType)
	resp, err := session.Client.SendMessage(context.Background(), recipient, messages[0])
	if err != nil {
		return nil, ErrorResponse(c, 500, "Failed to send media", "SEND_FAILED", err.Error())
	}
	for _, text := range messages[1:] {
		if _, err := session.Client.SendMessage(context.Background(), recipient, text); err != nil {
			return nil, ErrorResponse(c, 500, "The audio was sent, but its text was not", "SEND_FAILED", err.Error())
		}
	}

	return &resp, nil
}

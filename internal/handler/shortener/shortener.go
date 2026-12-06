package shortener

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	dto "github.com/GlebDurygin/go-url-shortener/internal/dto/url"
	"github.com/GlebDurygin/go-url-shortener/internal/middleware/auth"
	model "github.com/GlebDurygin/go-url-shortener/internal/model/url"
	service "github.com/GlebDurygin/go-url-shortener/internal/service/url"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/mailru/easyjson"
)

type Shortener struct {
	service service.URLService
	baseURL string
}

func NewShortener(baseURL string, urlService service.URLService) *Shortener {
	return &Shortener{
		service: urlService,
		baseURL: baseURL,
	}
}

func (s *Shortener) CreateShortenURL(c *gin.Context) {
	userID, ok := s.requireUserID(c)
	if !ok {
		return
	}

	body, err := s.validateURL(c)
	if err != nil {
		c.String(http.StatusBadRequest, "%s", err.Error())
		return
	}

	id, err := s.service.Save(c.Request.Context(), body, userID)
	if errors.Is(err, model.ErrConflict) {
		c.Data(http.StatusConflict, "text/plain", []byte(s.baseURL+"/"+id))
		return
	} else if err != nil {
		c.String(http.StatusInternalServerError, "%s", err.Error())
		return
	}

	c.Data(http.StatusCreated, "text/plain", []byte(s.baseURL+"/"+id))
}

func (s *Shortener) CreateShortenURLJson(c *gin.Context) {
	userID, ok := s.requireUserID(c)
	if !ok {
		return
	}

	body, err := s.validateURLJson(c)
	if err != nil {
		c.String(http.StatusBadRequest, "%s", err.Error())
		return
	}

	id, err := s.service.Save(c.Request.Context(), body, userID)
	if errors.Is(err, model.ErrConflict) {
		s.writeJSON(c, http.StatusConflict, dto.CreateURLResponse{Result: s.baseURL + "/" + id})
		return
	} else if err != nil {
		c.String(http.StatusInternalServerError, "%s", err.Error())
		return
	}

	s.writeJSON(c, http.StatusCreated, dto.CreateURLResponse{Result: s.baseURL + "/" + id})
}

func (s *Shortener) CreateShortenURLBatch(c *gin.Context) {
	userID, ok := s.requireUserID(c)
	if !ok {
		return
	}

	request, err := s.validateURLBatch(c)
	if err != nil {
		c.String(http.StatusBadRequest, "%s", err.Error())
		return
	}

	urls := make([]string, len(request))
	for i, item := range request {
		urls[i] = item.OriginalURL
	}
	ids, err := s.service.SaveAll(c.Request.Context(), urls, userID)
	if err != nil && !errors.Is(err, model.ErrConflict) {
		c.String(http.StatusInternalServerError, "%s", err.Error())
		return
	}

	response := make(dto.CreateURLBatchResponses, len(request))
	for i, item := range request {
		response[i] = dto.CreateURLBatchResponse{
			CorrelationID: item.CorrelationID,
			ShortURL:      s.baseURL + "/" + ids[i],
		}
	}
	s.writeJSON(c, http.StatusCreated, response)
}

func (s *Shortener) RedirectToOriginalURL(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		c.String(http.StatusBadRequest, "empty URL")
		return
	}

	result, err := s.service.FindByID(c.Request.Context(), id)
	if errors.Is(err, model.ErrNotFound) {
		c.String(http.StatusBadRequest, "unknown id")
		return
	}

	if err != nil {
		c.String(http.StatusInternalServerError, "%s", err.Error())
		return
	}

	if result.Deleted {
		c.Status(http.StatusGone)
		return
	}

	c.Header("Location", result.OriginalURL)
	c.Status(http.StatusTemporaryRedirect)
}

func (s *Shortener) GetUserURLs(c *gin.Context) {
	userID, ok := s.requireUserID(c)
	if !ok {
		return
	}

	urls, err := s.service.FindActiveByUserID(c.Request.Context(), userID)
	if err != nil {
		c.String(http.StatusInternalServerError, "%s", err.Error())
		return
	}

	if len(urls) == 0 {
		c.Status(http.StatusNoContent)
		return
	}

	response := make(dto.GetUserURLsResponse, 0, len(urls))
	for _, url := range urls {
		response = append(response, dto.GetUserURLResponse{
			ShortURL:    s.baseURL + "/" + url.ShortURL,
			OriginalURL: url.OriginalURL,
		})
	}
	s.writeJSON(c, http.StatusOK, response)
}

func (s *Shortener) DeleteUserURLs(c *gin.Context) {
	userID, ok := s.requireUserID(c)
	if !ok {
		return
	}

	shortURLs, err := s.validateDeleteURLs(c)
	if err != nil {
		c.String(http.StatusBadRequest, "%s", err.Error())
		return
	}

	if err := s.service.DeleteAll(c.Request.Context(), shortURLs, userID); err != nil {
		c.String(http.StatusServiceUnavailable, "%s", err.Error())
		return
	}
	c.Status(http.StatusAccepted)
}

func (s *Shortener) validateURL(c *gin.Context) (string, error) {
	body, err := s.readBody(c, "text/plain")
	if err != nil {
		return "", err
	}

	stringBody := strings.TrimSpace(string(body))
	if stringBody == "" {
		return "", errors.New("empty URL")
	}
	return stringBody, nil
}

func (s *Shortener) validateURLJson(c *gin.Context) (string, error) {
	body, err := s.readBody(c, "application/json")
	if err != nil {
		return "", err
	}

	var request dto.CreateURLRequest
	if err := easyjson.Unmarshal(body, &request); err != nil {
		return "", err
	}

	if err := binding.Validator.ValidateStruct(&request); err != nil {
		return "", err
	}
	return request.URL, nil
}

func (s *Shortener) validateURLBatch(c *gin.Context) (dto.CreateURLBatchRequests, error) {
	body, err := s.readBody(c, "application/json")
	if err != nil {
		return nil, err
	}

	var request dto.CreateURLBatchRequests
	if err := easyjson.Unmarshal(body, &request); err != nil {
		return nil, err
	}

	if len(request) == 0 {
		return nil, errors.New("empty batch")
	}

	if err := binding.Validator.ValidateStruct(&request); err != nil {
		return nil, err
	}
	return request, nil
}

func (s *Shortener) readBody(c *gin.Context, contentType string) ([]byte, error) {
	if c.ContentType() != contentType {
		return nil, errors.New("invalid Content-Type")
	}
	return io.ReadAll(c.Request.Body)
}

func (s *Shortener) writeJSON(c *gin.Context, status int, response easyjson.Marshaler) {
	body, err := easyjson.Marshal(response)
	if err != nil {
		c.String(http.StatusInternalServerError, "%s", err.Error())
		return
	}
	c.Data(status, "application/json", body)
}

func (s *Shortener) validateDeleteURLs(c *gin.Context) ([]string, error) {
	body, err := s.readBody(c, "application/json")
	if err != nil {
		return nil, err
	}

	var shortURLs []string
	if err := json.Unmarshal(body, &shortURLs); err != nil {
		return nil, err
	}

	if len(shortURLs) == 0 {
		return nil, errors.New("empty batch")
	}

	for _, shortURL := range shortURLs {
		if strings.TrimSpace(shortURL) == "" {
			return nil, errors.New("empty URL")
		}
	}
	return shortURLs, nil
}

func (s *Shortener) requireUserID(c *gin.Context) (string, bool) {
	userID := auth.GetUserID(c)
	if userID == "" {
		c.Status(http.StatusUnauthorized)
		return "", false
	}
	return userID, true
}

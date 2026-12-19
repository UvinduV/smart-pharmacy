package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Error codes used in the standard error body.
const (
	CodeBadRequest   = "bad_request"
	CodeUnauthorized = "unauthorized"
	CodeForbidden    = "forbidden"
	CodeNotFound     = "not_found"
	CodeConflict     = "conflict"
	CodeInternal     = "internal_error"
)

// ErrorBody is the single error format every endpoint returns:
// {"error": {"code": "not_found", "message": "drug not found"}}
type ErrorBody struct {
	Error ErrorDetail `json:"error"`
}

type ErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// OK sends 200 with the given data.
func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, data)
}

// Created sends 201 with the given data.
func Created(c *gin.Context, data any) {
	c.JSON(http.StatusCreated, data)
}

// Fail sends an error in the standard format and stops the handler chain.
func Fail(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, ErrorBody{Error: ErrorDetail{Code: code, Message: message}})
}

func BadRequest(c *gin.Context, message string) {
	Fail(c, http.StatusBadRequest, CodeBadRequest, message)
}
func Unauthorized(c *gin.Context, message string) {
	Fail(c, http.StatusUnauthorized, CodeUnauthorized, message)
}
func Forbidden(c *gin.Context, message string) { Fail(c, http.StatusForbidden, CodeForbidden, message) }
func NotFound(c *gin.Context, message string)  { Fail(c, http.StatusNotFound, CodeNotFound, message) }
func Conflict(c *gin.Context, message string)  { Fail(c, http.StatusConflict, CodeConflict, message) }
func Internal(c *gin.Context, message string) {
	Fail(c, http.StatusInternalServerError, CodeInternal, message)
}

// NoRoute answers unknown URLs in the standard format.
func NoRoute(c *gin.Context) {
	NotFound(c, "route not found")
}

// NoMethod answers wrong HTTP methods in the standard format.
func NoMethod(c *gin.Context) {
	Fail(c, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
}

// Recovery turns a panic into a 500 in the standard format (the stack goes to the log only).
func Recovery() gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, _ any) {
		Internal(c, "something went wrong")
	})
}

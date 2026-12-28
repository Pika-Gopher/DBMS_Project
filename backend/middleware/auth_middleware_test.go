package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func TestAuthMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("JWT_SECRET", "test-secret")
	router := gin.New()
	router.GET("/", AuthMiddleware("student"), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	tests := []struct {
		name   string
		claims jwt.MapClaims
		want   int
	}{
		{"valid", jwt.MapClaims{"sub": "507f1f77bcf86cd799439011", "role": "student", "exp": time.Now().Add(time.Hour).Unix()}, 204},
		{"wrong role", jwt.MapClaims{"sub": "507f1f77bcf86cd799439011", "role": "admin", "exp": time.Now().Add(time.Hour).Unix()}, 403},
		{"missing role", jwt.MapClaims{"sub": "507f1f77bcf86cd799439011", "exp": time.Now().Add(time.Hour).Unix()}, 401},
		{"invalid role type", jwt.MapClaims{"sub": "507f1f77bcf86cd799439011", "role": 1, "exp": time.Now().Add(time.Hour).Unix()}, 401},
		{"missing subject", jwt.MapClaims{"role": "student", "exp": time.Now().Add(time.Hour).Unix()}, 401},
		{"invalid subject", jwt.MapClaims{"sub": "bad", "role": "student", "exp": time.Now().Add(time.Hour).Unix()}, 401},
		{"missing expiry", jwt.MapClaims{"sub": "507f1f77bcf86cd799439011", "role": "student"}, 401},
		{"expired", jwt.MapClaims{"sub": "507f1f77bcf86cd799439011", "role": "student", "exp": time.Now().Add(-time.Hour).Unix()}, 401},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, tc.claims).SignedString([]byte("test-secret"))
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("Authorization", "Bearer "+token)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, req)
			if response.Code != tc.want {
				t.Fatalf("got %d, want %d", response.Code, tc.want)
			}
		})
	}
	wrongAlgorithm, err := jwt.NewWithClaims(jwt.SigningMethodHS512, jwt.MapClaims{"sub": "507f1f77bcf86cd799439011", "role": "student", "exp": time.Now().Add(time.Hour).Unix()}).SignedString([]byte("test-secret"))
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+wrongAlgorithm)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, req)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("unexpected algorithm status: %d", response.Code)
	}
}

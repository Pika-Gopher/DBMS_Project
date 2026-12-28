package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestHealthAndProtectedRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	client, err := mongo.NewClient(options.Client().ApplyURI("mongodb://127.0.0.1:27017"))
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	SetupRoutes(router, client.Database("test_only"))
	for _, tc := range []struct {
		path string
		want int
		body string
	}{
		{"/health", http.StatusOK, `{"message":"Server is running","status":"ok"}`},
		{"/api/v1/student/jobs", http.StatusUnauthorized, `{"error":"Authorization header is required"}`},
	} {
		t.Run(tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if w.Code != tc.want || w.Body.String() != tc.body {
				t.Fatalf("got %d %s; want %d %s", w.Code, w.Body.String(), tc.want, tc.body)
			}
		})
	}
}

func TestRolePathMustMatchToken(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret")
	gin.SetMode(gin.TestMode)
	client, err := mongo.NewClient(options.Client().ApplyURI("mongodb://127.0.0.1:27017"))
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	SetupRoutes(router, client.Database("test_only"))
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": "507f1f77bcf86cd799439011", "role": "student", "exp": time.Now().Add(time.Hour).Unix()}).SignedString([]byte("test-secret"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ method, path string }{{http.MethodGet, "/api/v1/profile/admin"}, {http.MethodGet, "/api/v1/dashboard/admin"}, {http.MethodPut, "/api/v1/profile/admin"}} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			req.Header.Set("Authorization", "Bearer "+token)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != http.StatusForbidden {
				t.Fatalf("got %d: %s", w.Code, w.Body.String())
			}
		})
	}
}

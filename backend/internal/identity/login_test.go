package identity

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"backend/models"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"golang.org/x/crypto/bcrypt"
)

type fakeUsers struct {
	user models.User
	err  error
}

func (f fakeUsers) FindByEmail(_ context.Context, email string) (models.User, error) {
	if email != f.user.Email {
		return models.User{}, errors.New("not found")
	}
	return f.user, f.err
}

func TestLoginContract(t *testing.T) {
	gin.SetMode(gin.TestMode)
	hash, err := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	id := primitive.NewObjectID()
	svc := loginService{users: fakeUsers{user: models.User{ID: id, Email: "student@example.test", FirstName: "Test", Role: "student", PasswordHash: string(hash)}}, secret: []byte("secret")}
	r := gin.New()
	r.POST("/login", loginHandler(svc))
	for _, tc := range []struct {
		name, body string
		status     int
	}{
		{"valid", `{"email":"student@example.test","password":"password123"}`, 200},
		{"wrong password", `{"email":"student@example.test","password":"incorrect"}`, 401},
		{"unknown email", `{"email":"missing@example.test","password":"password123"}`, 401},
		{"invalid input", `{"email":"invalid","password":"x"}`, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != tc.status {
				t.Fatalf("got %d: %s", w.Code, w.Body.String())
			}
			if tc.status != 200 {
				return
			}
			var response struct {
				Token string `json:"token"`
				User  struct {
					ID   string `json:"id"`
					Role string `json:"role"`
				} `json:"user"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if response.User.ID != id.Hex() || response.User.Role != "student" {
				t.Fatalf("unexpected user: %+v", response.User)
			}
			token, err := jwt.Parse(response.Token, func(token *jwt.Token) (interface{}, error) { return []byte("secret"), nil })
			if err != nil || !token.Valid {
				t.Fatalf("invalid token: %v", err)
			}
			claims := token.Claims.(jwt.MapClaims)
			if claims["sub"] != id.Hex() || claims["role"] != "student" {
				t.Fatalf("unexpected claims: %v", claims)
			}
			exp, err := claims.GetExpirationTime()
			if err != nil || exp == nil || time.Until(exp.Time) < 71*time.Hour {
				t.Fatalf("unexpected expiration: %v", exp)
			}
		})
	}
}

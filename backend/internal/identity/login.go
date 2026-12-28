package identity

import (
	"context"
	"errors"
	"time"

	"backend/models"
	"github.com/golang-jwt/jwt/v5"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"golang.org/x/crypto/bcrypt"
)

var ErrInvalidCredentials = errors.New("invalid email or password")

type userReader interface {
	FindByEmail(context.Context, string) (models.User, error)
}

type mongoUsers struct{ collection *mongo.Collection }

func (r mongoUsers) FindByEmail(ctx context.Context, email string) (models.User, error) {
	var user models.User
	err := r.collection.FindOne(ctx, bson.M{"email": email}).Decode(&user)
	return user, err
}

type loginService struct {
	users  userReader
	secret []byte
}

func (s loginService) login(ctx context.Context, email, password string) (models.User, string, error) {
	user, err := s.users.FindByEmail(ctx, email)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return models.User{}, "", ErrInvalidCredentials
	}
	claims := jwt.MapClaims{
		"sub": user.ID.Hex(), "role": user.Role, "exp": time.Now().Add(72 * time.Hour).Unix(),
	}
	if user.CredentialVersion != nil {
		claims["cv"] = user.CredentialVersion.Hex()
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(s.secret)
	return user, signed, err
}

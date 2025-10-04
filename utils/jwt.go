package utils

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const JWT_SECRET = "secretQiO87ded6Hq2JhQw2Dh6Q2H6"

// GenerateToken generates a new token for the user
// @param userId The user ID
// @return The token
// @return An error if the token generation fails
func GenerateToken(userId string) (string, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": userId,
		"exp": time.Now().Add(time.Hour * 1).Unix(),
		"iat": time.Now().Unix(),
	})
	return token.SignedString([]byte(GetEnv("JWT_SECRET", JWT_SECRET)))
}

// VerifyToken verifies the token and returns the user ID
// @param tokenString The token to verify
// @return The user ID
// @return An error if the token is invalid
func VerifyToken(tokenString string) (string, error) {
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		// Verify the signing method
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(GetEnv("JWT_SECRET", JWT_SECRET)), nil
	})
	if err != nil {
		fmt.Println("Error parsing token:", err)
		return "", errors.New("error parsing token")
	}

	tokenIsValid := token.Valid
	if !tokenIsValid {
		return "", errors.New("token is invalid")
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return "", errors.New("token claims are invalid")
	}
	userId, ok := claims["sub"].(string)
	if !ok {
		return "", errors.New("user ID is invalid")
	}
	return userId, nil
}

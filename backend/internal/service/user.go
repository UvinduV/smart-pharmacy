package service

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"golang.org/x/crypto/bcrypt"

	"pharmacy/internal/models"
	"pharmacy/internal/repository"
)

// ValidationError carries a message that is safe to show to the API caller.
type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }

var (
	ErrEmailTaken = errors.New("a user with this email already exists")
	// ErrSelfChange stops an admin from locking themselves out.
	ErrSelfChange = errors.New("you cannot deactivate or change the role of your own account")
)

const (
	minPasswordLen = 8
	maxPasswordLen = 72 // bcrypt ignores everything after 72 bytes
)

type UserService struct {
	users *repository.UserRepository
}

func NewUserService(users *repository.UserRepository) *UserService {
	return &UserService{users: users}
}

type CreateUserInput struct {
	Name     string
	Email    string
	Password string
	Role     models.Role
}

type UpdateUserInput struct {
	Name     *string
	Email    *string
	Role     *models.Role
	Password *string // set to reset the password
}

func (s *UserService) Create(ctx context.Context, in CreateUserInput) (*models.User, error) {
	name, err := validName(in.Name)
	if err != nil {
		return nil, err
	}
	email, err := validEmail(in.Email)
	if err != nil {
		return nil, err
	}
	if err := validPassword(in.Password); err != nil {
		return nil, err
	}
	if !in.Role.Valid() {
		return nil, &ValidationError{"role must be admin, pharmacist or cashier"}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	u := &models.User{
		Name: name, Email: email, PasswordHash: string(hash),
		Role: in.Role, Active: true, CreatedAt: time.Now().UTC(),
	}
	if err := s.users.Insert(ctx, u); errors.Is(err, repository.ErrDuplicate) {
		return nil, ErrEmailTaken
	} else if err != nil {
		return nil, err
	}
	return u, nil
}

func (s *UserService) List(ctx context.Context) ([]models.User, error) {
	return s.users.List(ctx)
}

func (s *UserService) Get(ctx context.Context, id bson.ObjectID) (*models.User, error) {
	return s.users.FindByID(ctx, id)
}

// Update changes only the fields that are present in the input.
func (s *UserService) Update(ctx context.Context, actor *models.User, id bson.ObjectID, in UpdateUserInput) (*models.User, error) {
	set := bson.M{}
	if in.Name != nil {
		name, err := validName(*in.Name)
		if err != nil {
			return nil, err
		}
		set["name"] = name
	}
	if in.Email != nil {
		email, err := validEmail(*in.Email)
		if err != nil {
			return nil, err
		}
		set["email"] = email
	}
	if in.Role != nil {
		if !in.Role.Valid() {
			return nil, &ValidationError{"role must be admin, pharmacist or cashier"}
		}
		if actor.ID == id && *in.Role != actor.Role {
			return nil, ErrSelfChange
		}
		set["role"] = *in.Role
	}
	if in.Password != nil {
		if err := validPassword(*in.Password); err != nil {
			return nil, err
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(*in.Password), bcrypt.DefaultCost)
		if err != nil {
			return nil, err
		}
		set["password_hash"] = string(hash)
	}
	if len(set) == 0 {
		return nil, &ValidationError{"nothing to update"}
	}

	u, err := s.users.UpdateFields(ctx, id, set)
	if errors.Is(err, repository.ErrDuplicate) {
		return nil, ErrEmailTaken
	}
	return u, err
}

// SetActive activates or deactivates an account. Deactivated users cannot log in.
func (s *UserService) SetActive(ctx context.Context, actor *models.User, id bson.ObjectID, active bool) (*models.User, error) {
	if actor.ID == id && !active {
		return nil, ErrSelfChange
	}
	return s.users.UpdateFields(ctx, id, bson.M{"active": active})
}

// ---------- validation ----------

func validName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 {
		return "", &ValidationError{"name is required (max 100 characters)"}
	}
	return name, nil
}

func validEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return "", &ValidationError{"email is not valid"}
	}
	return email, nil
}

func validPassword(p string) error {
	if len(p) < minPasswordLen || len(p) > maxPasswordLen {
		return &ValidationError{"password must be 8 to 72 characters"}
	}
	return nil
}

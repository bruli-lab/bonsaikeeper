package care

import (
	"slices"

	"github.com/google/uuid"
)

const MaxProducts = 5

type ProductDose struct {
	ProductID uuid.UUID
	Dose      Dose
}

func ProductIDs(products []ProductDose) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(products))
	for _, p := range products {
		ids = append(ids, p.ProductID)
	}
	return ids
}

func ValidateProducts(products []ProductDose) error {
	return validateProducts(products)
}

func validateProducts(products []ProductDose) error {
	if len(products) == 0 {
		return ErrInvalidProduct
	}
	if len(products) > MaxProducts {
		return ErrTooManyProducts
	}
	for i, p := range products {
		if p.ProductID == uuid.Nil {
			return ErrInvalidProduct
		}
		if slices.ContainsFunc(products[:i], func(other ProductDose) bool { return other.ProductID == p.ProductID }) {
			return ErrDuplicateProduct
		}
	}
	return nil
}

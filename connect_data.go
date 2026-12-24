package dpay

import (
	"encoding/base64"
	"reflect"

	"github.com/dpayglobal/dpay-go-sdk/internal/wire"
)

// The request structs of the onboarding are named by the API fields. A nil (or
// zero) field is not sent, while false, 0, an empty string and an empty slice set
// through a pointer or a non-nil slice are. NullFields lists the API names of the
// fields to send as null. Strings are sent as given and the API validates the data:
// see APIError.FieldErrors.

// OnboardingRequest is the data of a new seller for Onboarding.Create.
type OnboardingRequest struct {
	// PartnerExternalRef is your own reference of the seller, required: at most 128
	// letters, digits, ".", "_" and "-", unique across all your channels.
	PartnerExternalRef string  `json:"partner_external_ref"`
	FirstName          *string `json:"first_name"`
	LastName           *string `json:"last_name"`
	Email              *string `json:"email"`
	// Phone has 9 digits, without a country prefix.
	Phone *string `json:"phone"`
	// Channel is your channel key, needed only when you have several channels.
	Channel *string `json:"channel"`
	// Consents are the ids of the accepted consents, see Consents.List.
	Consents []int64 `json:"consents"`

	NullFields []string `json:"-"`
}

// ConnectCompany is the company segment of an onboarding. With HasNIP false the
// seller becomes a natural person and the company data are cleared.
type ConnectCompany struct {
	HasNIP      *bool   `json:"has_nip"`
	NIP         *string `json:"nip"`
	CompanyName *string `json:"company_name"`
	// RegistrationType is the legal form of the company; 0 is a valid value.
	RegistrationType *int    `json:"registration_type"`
	Street           *string `json:"street"`
	StreetNumber     *string `json:"street_number"`
	ApartmentNumber  *string `json:"apartment_number"`
	PostalCode       *string `json:"postal_code"`
	City             *string `json:"city"`
	Voivodeship      *string `json:"voivodeship"`
	CountryCode      *string `json:"country_code"`

	HasOtherCorrespondenceAddress *bool   `json:"company_has_other_correspondence_address"`
	CorrespondenceStreet          *string `json:"company_correspondence_street"`
	CorrespondenceStreetNumber    *string `json:"company_correspondence_street_number"`
	CorrespondenceApartmentNumber *string `json:"company_correspondence_apartment_number"`
	CorrespondencePostalCode      *string `json:"company_correspondence_postal_code"`
	CorrespondenceCity            *string `json:"company_correspondence_city"`
	CorrespondenceVoivodeship     *string `json:"company_correspondence_voivodeship"`
	CorrespondenceCountryCode     *string `json:"company_correspondence_country_code"`

	NullFields []string `json:"-"`
}

// ConnectBankAccount is the bank account segment of an onboarding: the payout
// account and the business profile.
type ConnectBankAccount struct {
	AccountNumber *string `json:"account_number"`
	NoWebsite     *bool   `json:"no_website"`
	URLAddress    *string `json:"url_address"`
	// Turnover is the expected monthly turnover in whole PLN.
	Turnover *int64 `json:"turnover"`
	// AvgTransactionValue is the average payment in whole PLN.
	AvgTransactionValue     *int64  `json:"avg_transaction_value"`
	MonthlyTransactions     *int64  `json:"monthly_transactions"`
	RelationshipPurpose     *bool   `json:"relationship_purpose"`
	ShopIndustryID          *int64  `json:"shop_industry_id"`
	ShopIndustryDescription *string `json:"shop_industry_description"`
	NoActivityCode          *bool   `json:"no_activity_code"`
	MainActivityCode        *string `json:"main_activity_code"`
	MainActivityDescription *string `json:"main_activity_description"`

	NullFields []string `json:"-"`
}

// ConnectIdentity is the identity segment of an onboarding: a natural person or a
// sole trader, not a representative of a company.
type ConnectIdentity struct {
	PESEL                  *string              `json:"pesel"`
	DocumentType           IdentityDocumentType `json:"document_type"`
	DocumentIssuingCountry *string              `json:"document_issuing_country"`
	DocumentSerial         *string              `json:"document_serial"`
	DocumentIssuer         *string              `json:"document_issuer"`
	// DocumentExpirationDate is a Y-m-d date.
	DocumentExpirationDate *string  `json:"document_expiration_date"`
	Street                 *string  `json:"street"`
	StreetNumber           *string  `json:"street_number"`
	ApartmentNumber        *string  `json:"apartment_number"`
	PostalCode             *string  `json:"postal_code"`
	City                   *string  `json:"city"`
	Voivodeship            *string  `json:"voivodeship"`
	CountryCode            *string  `json:"country_code"`
	CountryOfBirth         *string  `json:"country_of_birth"`
	Citizenships           []string `json:"citizenships"`

	HasOtherRegisteredAddress *bool   `json:"has_other_registered_address"`
	RegisteredStreet          *string `json:"registered_street"`
	RegisteredStreetNumber    *string `json:"registered_street_number"`
	RegisteredApartmentNumber *string `json:"registered_apartment_number"`
	RegisteredPostalCode      *string `json:"registered_postal_code"`
	RegisteredCity            *string `json:"registered_city"`
	RegisteredVoivodeship     *string `json:"registered_voivodeship"`
	RegisteredCountryCode     *string `json:"registered_country_code"`

	HasOtherCorrespondenceAddress *bool   `json:"has_other_correspondence_address"`
	CorrespondenceStreet          *string `json:"correspondence_street"`
	CorrespondenceStreetNumber    *string `json:"correspondence_street_number"`
	CorrespondenceApartmentNumber *string `json:"correspondence_apartment_number"`
	CorrespondencePostalCode      *string `json:"correspondence_postal_code"`
	CorrespondenceCity            *string `json:"correspondence_city"`
	CorrespondenceVoivodeship     *string `json:"correspondence_voivodeship"`
	CorrespondenceCountryCode     *string `json:"correspondence_country_code"`

	NullFields []string `json:"-"`
}

// ConnectBeneficiary is a beneficial owner of a company, for Onboarding.AddBeneficiary.
type ConnectBeneficiary struct {
	FirstName *string `json:"first_name"`
	LastName  *string `json:"last_name"`
	// PEP tells whether the person is a politically exposed person.
	PEP                    *bool                   `json:"pep"`
	PESEL                  *string                 `json:"pesel"`
	DocumentType           BeneficiaryDocumentType `json:"document_type"`
	DocumentIssuingCountry *string                 `json:"document_issuing_country"`
	DocumentSerial         *string                 `json:"document_serial"`
	// DocumentExpiration is a Y-m-d date.
	DocumentExpiration *string  `json:"document_expiration"`
	Street             *string  `json:"street"`
	StreetNumber       *string  `json:"street_number"`
	ApartmentNumber    *string  `json:"apartment_number"`
	PostalCode         *string  `json:"postal_code"`
	City               *string  `json:"city"`
	Voivodeship        *string  `json:"voivodeship"`
	CountryCode        *string  `json:"country_code"`
	CountryOfBirth     *string  `json:"country_of_birth"`
	Citizenships       []string `json:"citizenships"`

	HasOtherRegisteredAddress *bool   `json:"has_other_registered_address"`
	RegisteredStreet          *string `json:"registered_street"`
	RegisteredStreetNumber    *string `json:"registered_street_number"`
	RegisteredApartmentNumber *string `json:"registered_apartment_number"`
	RegisteredPostalCode      *string `json:"registered_postal_code"`
	RegisteredCity            *string `json:"registered_city"`
	RegisteredVoivodeship     *string `json:"registered_voivodeship"`
	RegisteredCountryCode     *string `json:"registered_country_code"`

	HasOtherCorrespondenceAddress *bool   `json:"has_other_correspondence_address"`
	CorrespondenceStreet          *string `json:"correspondence_street"`
	CorrespondenceStreetNumber    *string `json:"correspondence_street_number"`
	CorrespondenceApartmentNumber *string `json:"correspondence_apartment_number"`
	CorrespondencePostalCode      *string `json:"correspondence_postal_code"`
	CorrespondenceCity            *string `json:"correspondence_city"`
	CorrespondenceVoivodeship     *string `json:"correspondence_voivodeship"`
	CorrespondenceCountryCode     *string `json:"correspondence_country_code"`

	WealthSources      []string `json:"wealth_sources"`
	WealthSourcesOther *string  `json:"wealth_sources_other"`
	// BOBasis is why the person is a beneficial owner, e.g. ownership.
	BOBasis            *string  `json:"bo_basis"`
	BOOwnershipPercent *float64 `json:"bo_ownership_percent"`
	BOControlPath      *string  `json:"bo_control_path"`
	ControlRights      []string `json:"control_rights"`
	ControlRightsNote  *string  `json:"control_rights_note"`

	NullFields []string `json:"-"`
}

// InvitationRequest is the person to invite with Invitations.Create.
type InvitationRequest struct {
	Role      InvitationRole `json:"role"`
	FirstName *string        `json:"first_name"`
	LastName  *string        `json:"last_name"`
	Email     *string        `json:"email"`
	// Phone has 9 digits, without a country prefix.
	Phone *string `json:"phone"`
	// ExternalRef is your own reference of the invitation. It makes the call
	// repeatable and is the id of the invitation in webhook events.
	ExternalRef *string `json:"external_ref"`
	// PowerOfAttorneyDocumentID is UploadedDocument.DocumentID of the power of attorney.
	PowerOfAttorneyDocumentID *int64 `json:"power_of_attorney_document_id"`

	NullFields []string `json:"-"`
}

// ActivationRequest starts the activation payment with Activation.Start.
type ActivationRequest struct {
	// BankID is ActivationBank.BankID.
	BankID         *string        `json:"bank_id"`
	AccountVariant AccountVariant `json:"account_variant"`
	PromoCode      *string        `json:"promo_code"`

	NullFields []string `json:"-"`
}

// OwnerVerificationRequest selects the bank for Activation.VerifyOwner.
type OwnerVerificationRequest struct {
	// BankID is ActivationBank.BankID of a bank listed for
	// ActivationBankPurposeAccountOwnership.
	BankID         *string        `json:"bank_id"`
	AccountVariant AccountVariant `json:"account_variant"`

	NullFields []string `json:"-"`
}

// connectBody encodes a request struct described at the top of this file, given by
// pointer; a nil pointer gives an empty object.
func connectBody(data any) (*wire.Body, error) {
	body := wire.NewBody()
	pointer := reflect.ValueOf(data)
	if pointer.IsNil() {
		return body, nil
	}
	value := pointer.Elem()
	nulls := map[string]bool{}
	nullFields, _ := value.FieldByName("NullFields").Interface().([]string)
	for _, name := range nullFields {
		nulls[name] = true
	}

	for index := 0; index < value.NumField(); index++ {
		name := value.Type().Field(index).Tag.Get("json")
		if name == "-" {
			continue
		}
		field := value.Field(index)
		switch {
		case nulls[name]:
			if !field.IsZero() {
				return nil, newValidationError("Field " + name + " is both set and listed in NullFields")
			}
			body.Set(name, nil)
			delete(nulls, name)
		case field.IsZero():
			// a nil pointer, a nil slice or an enum left empty - not sent
		case field.Kind() == reflect.Pointer:
			body.Set(name, field.Elem().Interface())
		default:
			body.Set(name, field.Interface())
		}
	}
	for _, name := range nullFields {
		if nulls[name] {
			return nil, newValidationError(`Unknown field "` + name + `" in NullFields`)
		}
	}
	return body, nil
}

// ConnectDocument is a file for Onboarding.UploadDocument: PDF, PNG, JPG or TIFF,
// up to 5 MB. Create it with NewConnectDocument or NewRegulatedDocument.
type ConnectDocument struct {
	documentType ConnectDocumentType
	subject      string
	documentID   *int64
	filename     string
	contents     []byte
}

// NewConnectDocument returns a document of an onboarding. subject says whom or what
// it concerns (up to 64 characters); the extension of filename decides the file
// type; contents are the raw bytes of the file, not base64.
func NewConnectDocument(documentType ConnectDocumentType, subject, filename string, contents []byte) *ConnectDocument {
	return &ConnectDocument{documentType: documentType, subject: subject, filename: filename, contents: contents}
}

// NewRegulatedDocument returns a document required for a regulated activity.
// documentID is the id of the required document received from dpay, not
// UploadedDocument.DocumentID; filename and contents are as in NewConnectDocument.
func NewRegulatedDocument(documentID int64, filename string, contents []byte) *ConnectDocument {
	return &ConnectDocument{documentID: &documentID, filename: filename, contents: contents}
}

func (d *ConnectDocument) toBody() (*wire.Body, error) {
	if d == nil {
		return nil, newValidationError("Document is required")
	}
	body := wire.NewBody()
	if d.documentID != nil {
		body.Set("document_id", *d.documentID)
	} else {
		body.Set("document_type", d.documentType)
		body.Set("subject", d.subject)
	}
	body.Set("filename", d.filename)
	body.Set("content_base64", base64.StdEncoding.EncodeToString(d.contents))
	return body, nil
}

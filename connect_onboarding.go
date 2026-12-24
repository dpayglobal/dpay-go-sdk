package dpay

import (
	"context"

	"github.com/dpayglobal/dpay-go-sdk/internal/wire"
)

// ConsentService lists the consents a new seller has to accept.
type ConsentService struct {
	api *connectAPI
}

// List returns the current consents for new sellers. Show them, then pass the
// accepted ids in OnboardingRequest.Consents. channel is your channel key, needed
// only when your channels have different consents; empty otherwise.
func (s *ConsentService) List(ctx context.Context, channel string) (*ConsentList, error) {
	data, err := s.api.get(ctx, "/consents", connectQuery{"channel": channel})
	if err != nil {
		return nil, err
	}
	return &ConsentList{raw: data}, nil
}

// OnboardingService runs the onboarding of a seller: create a draft, fill in the
// data segments, then finalize it and send the seller to NextAction.URL.
//
// Every update replaces the whole segment, so send all its fields each time.
type OnboardingService struct {
	api *connectAPI
}

// Create creates a draft. Repeating the same call after a network error ends with a
// validation error on email, because the address is already taken: check with Get
// first and create again only after ErrNotFound.
func (s *OnboardingService) Create(ctx context.Context, request *OnboardingRequest) (*Onboarding, error) {
	if request == nil {
		request = &OnboardingRequest{}
	}
	if err := validateConnectPath(request.PartnerExternalRef, "partner_external_ref"); err != nil {
		return nil, err
	}
	if len(request.PartnerExternalRef) > maxNewSellerRefLength {
		return nil, newValidationError("partner_external_ref must be at most 128 characters")
	}
	body, err := connectBody(request)
	if err != nil {
		return nil, err
	}
	data, err := s.api.partner(ctx, "POST", "/onboarding", body)
	if err != nil {
		return nil, err
	}
	return newOnboarding(data), nil
}

// Get returns an onboarding with the next step and the invited people.
func (s *OnboardingService) Get(ctx context.Context, ref string) (*OnboardingDetails, error) {
	path, err := sellerPath("/onboarding", ref, "")
	if err != nil {
		return nil, err
	}
	data, err := s.api.get(ctx, path, nil)
	if err != nil {
		return nil, err
	}
	return &OnboardingDetails{Onboarding{raw: data}}, nil
}

// List returns one page of onboardings, newest first; nil params give the first page.
func (s *OnboardingService) List(ctx context.Context, params *CursorParams) (*CursorPage[Onboarding], error) {
	return getCursorPage(ctx, s.api, "/onboarding", params, newOnboarding)
}

// Iterate walks all onboardings page by page, newest first:
//
//	sellers := client.Onboarding.Iterate(ctx, nil)
//	for sellers.Next() {
//		handle(sellers.Item())
//	}
//	if err := sellers.Err(); err != nil {
//		// ...
//	}
func (s *OnboardingService) Iterate(ctx context.Context, params *CursorParams) *CursorIterator[Onboarding] {
	return newCursorIterator(params, func(params *CursorParams) (*CursorPage[Onboarding], error) {
		return s.List(ctx, params)
	})
}

// Finalize checks what is missing and returns the next step. It changes nothing and
// can be repeated in every state.
func (s *OnboardingService) Finalize(ctx context.Context, ref string) (*OnboardingFinalization, error) {
	data, err := s.send(ctx, "POST", ref, "/finalize", wire.NewBody())
	if err != nil {
		return nil, err
	}
	return &OnboardingFinalization{Onboarding{raw: data}}, nil
}

// UpdateCompany replaces the company data.
func (s *OnboardingService) UpdateCompany(ctx context.Context, ref string, company *ConnectCompany) (*Onboarding, error) {
	return s.update(ctx, ref, "/company", company)
}

// UpdateBankAccount replaces the payout account and the business profile. Set the
// company segment first.
func (s *OnboardingService) UpdateBankAccount(ctx context.Context, ref string, account *ConnectBankAccount) (*Onboarding, error) {
	return s.update(ctx, ref, "/bank-account", account)
}

// UpdateIdentity replaces the identity of a natural person or a sole trader.
func (s *OnboardingService) UpdateIdentity(ctx context.Context, ref string, identity *ConnectIdentity) (*Onboarding, error) {
	return s.update(ctx, ref, "/identity", identity)
}

// UpdateRepresentation says whether the person who fills in the onboarding may
// represent the company. Companies only.
func (s *OnboardingService) UpdateRepresentation(ctx context.Context, ref string, isRepresentative bool) (*OnboardingRepresentation, error) {
	body := wire.NewBody()
	body.Set("is_representative", isRepresentative)
	data, err := s.send(ctx, "PATCH", ref, "/representation", body)
	if err != nil {
		return nil, err
	}
	return &OnboardingRepresentation{Onboarding{raw: data}}, nil
}

// UploadDocument stores a document. Every call stores another file - do not repeat
// it blindly.
func (s *OnboardingService) UploadDocument(ctx context.Context, ref string, document *ConnectDocument) (*UploadedDocument, error) {
	body, err := document.toBody()
	if err != nil {
		return nil, err
	}
	data, err := s.send(ctx, "POST", ref, "/documents", body)
	if err != nil {
		return nil, err
	}
	return &UploadedDocument{Onboarding{raw: data}}, nil
}

// AddBeneficiary adds a beneficial owner of a company. The same PESEL replaces the
// entry, so the call can be repeated.
func (s *OnboardingService) AddBeneficiary(ctx context.Context, ref string, beneficiary *ConnectBeneficiary) (*AddedBeneficiary, error) {
	body, err := connectBody(beneficiary)
	if err != nil {
		return nil, err
	}
	data, err := s.send(ctx, "POST", ref, "/beneficiaries", body)
	if err != nil {
		return nil, err
	}
	return &AddedBeneficiary{Onboarding{raw: data}}, nil
}

// RemoveBeneficiary removes a beneficial owner; uuid is AddedBeneficiary.BeneficiaryUUID.
func (s *OnboardingService) RemoveBeneficiary(ctx context.Context, ref, uuid string) (*Onboarding, error) {
	if err := validateConnectPath(uuid, "uuid"); err != nil {
		return nil, err
	}
	data, err := s.send(ctx, "DELETE", ref, "/beneficiaries/"+uuid, nil)
	if err != nil {
		return nil, err
	}
	return newOnboarding(data), nil
}

func (s *OnboardingService) update(ctx context.Context, ref, suffix string, segment any) (*Onboarding, error) {
	body, err := connectBody(segment)
	if err != nil {
		return nil, err
	}
	data, err := s.send(ctx, "PATCH", ref, suffix, body)
	if err != nil {
		return nil, err
	}
	return newOnboarding(data), nil
}

func (s *OnboardingService) send(ctx context.Context, method, ref, suffix string, body *wire.Body) (map[string]any, error) {
	path, err := sellerPath("/onboarding", ref, suffix)
	if err != nil {
		return nil, err
	}
	return s.api.partner(ctx, method, path, body)
}

// InvitationService invites the other representatives and beneficial owners of a company.
type InvitationService struct {
	api *connectAPI
}

// Create invites a person by e-mail and SMS. With your own ExternalRef a repeated
// call returns the existing invitation (also a cancelled or expired one) and sends
// nothing; without it every call invites again.
func (s *InvitationService) Create(ctx context.Context, ref string, request *InvitationRequest) (*Invitation, error) {
	body, err := connectBody(request)
	if err != nil {
		return nil, err
	}
	return s.send(ctx, "POST", ref, "", body)
}

// List returns all invitations of the onboarding, oldest first.
func (s *InvitationService) List(ctx context.Context, ref string) ([]*Invitation, error) {
	path, err := sellerPath("/onboarding", ref, "/invitations")
	if err != nil {
		return nil, err
	}
	data, err := s.api.get(ctx, path, nil)
	if err != nil {
		return nil, err
	}
	return models(data, "invitations", newInvitation), nil
}

// Resend sends the invitation again and extends it. At most once a minute: earlier
// the API answers with ErrRateLimit and a nil RateLimitError.RetryAfter.
func (s *InvitationService) Resend(ctx context.Context, ref string, id int64) (*Invitation, error) {
	segment, err := connectID(id, "id")
	if err != nil {
		return nil, err
	}
	return s.send(ctx, "POST", ref, "/"+segment+"/resend", wire.NewBody())
}

// Cancel cancels the invitation.
func (s *InvitationService) Cancel(ctx context.Context, ref string, id int64) (*Invitation, error) {
	segment, err := connectID(id, "id")
	if err != nil {
		return nil, err
	}
	return s.send(ctx, "DELETE", ref, "/"+segment, nil)
}

func (s *InvitationService) send(ctx context.Context, method, ref, suffix string, body *wire.Body) (*Invitation, error) {
	path, err := sellerPath("/onboarding", ref, "/invitations"+suffix)
	if err != nil {
		return nil, err
	}
	data, err := s.api.partner(ctx, method, path, body)
	if err != nil {
		return nil, err
	}
	return newInvitation(data), nil
}

// ActivationService runs the activation payment of a new seller and the check of the
// account owner. When the API answers 503 (ErrServer), send the seller to
// NextAction.URL of the onboarding instead.
type ActivationService struct {
	api *connectAPI
}

// Banks returns the banks for the activation payment, or for VerifyOwner with
// ActivationBankPurposeAccountOwnership; an empty purpose means the activation payment.
func (s *ActivationService) Banks(ctx context.Context, ref string, purpose ActivationBankPurpose) ([]*ActivationBank, error) {
	path, err := sellerPath("/onboarding", ref, "/activation/banks")
	if err != nil {
		return nil, err
	}
	data, err := s.api.get(ctx, path, connectQuery{"purpose": string(purpose)})
	if err != nil {
		return nil, err
	}
	return models(data, "data", newActivationBank), nil
}

// Start starts the activation payment. A repeated call resumes the open attempt (and
// then ignores another bank or promo code), so it does not charge twice.
func (s *ActivationService) Start(ctx context.Context, ref string, request *ActivationRequest) (*ActivationPayment, error) {
	data, err := s.post(ctx, ref, "/activation", request)
	if err != nil {
		return nil, err
	}
	return &ActivationPayment{raw: data}, nil
}

// Status returns the state and the price of the activation. promo is a promo code to
// preview the price with, empty for none; an unknown code is ignored.
func (s *ActivationService) Status(ctx context.Context, ref, promo string) (*ActivationStatus, error) {
	path, err := sellerPath("/onboarding", ref, "/activation")
	if err != nil {
		return nil, err
	}
	data, err := s.api.get(ctx, path, connectQuery{"promo": promo})
	if err != nil {
		return nil, err
	}
	return &ActivationStatus{raw: data}, nil
}

// VerifyOwner starts a check of the account owner at the bank. Every call opens a new
// session. With a nil request the bank and the variant of the activation payment are used.
func (s *ActivationService) VerifyOwner(ctx context.Context, ref string, request *OwnerVerificationRequest) (*OwnerVerification, error) {
	data, err := s.post(ctx, ref, "/activation/verify-owner", request)
	if err != nil {
		return nil, err
	}
	return &OwnerVerification{raw: data}, nil
}

func (s *ActivationService) post(ctx context.Context, ref, suffix string, request any) (map[string]any, error) {
	path, err := sellerPath("/onboarding", ref, suffix)
	if err != nil {
		return nil, err
	}
	body, err := connectBody(request)
	if err != nil {
		return nil, err
	}
	return s.api.partner(ctx, "POST", path, body)
}

// ConsentList is the result of Consents.List.
type ConsentList struct {
	raw map[string]any
}

// Locale returns the language of the texts.
func (l *ConsentList) Locale() string { return stringOrInt(l.raw, "locale") }

// Audience returns business or creators.
func (l *ConsentList) Audience() string { return stringOrInt(l.raw, "audience") }

// Items returns the consents, required ones first.
func (l *ConsentList) Items() []*Consent { return models(l.raw, "data", newConsent) }

// Raw returns the decoded response body.
func (l *ConsentList) Raw() map[string]any { return l.raw }

// Consent is one consent text shown to a new seller.
type Consent struct {
	raw map[string]any
}

func newConsent(data map[string]any) *Consent { return &Consent{raw: data} }

// ID returns the id to pass in OnboardingRequest.Consents. It changes with every new
// version of the text.
func (c *Consent) ID() int64 { return jsonIntOrZero(c.raw, "id") }

// Key returns the stable name, e.g. terms or privacy.
func (c *Consent) Key() string { return stringOrInt(c.raw, "key") }

// Version returns the version of the text.
func (c *Consent) Version() string { return stringOrInt(c.raw, "version") }

// IsRequired reports whether the seller has to accept it.
func (c *Consent) IsRequired() bool { return isTrue(c.raw, "required") }

// Title returns the title.
func (c *Consent) Title() string { return stringOrInt(c.raw, "title") }

// ContentMarkdown returns the text in Markdown.
func (c *Consent) ContentMarkdown() string { return stringOrInt(c.raw, "content_markdown") }

// Raw returns the consent exactly as the API sent it.
func (c *Consent) Raw() map[string]any { return c.raw }

// Onboarding is the onboarding of a seller: the fields every onboarding operation returns.
type Onboarding struct {
	raw map[string]any
}

func newOnboarding(data map[string]any) *Onboarding { return &Onboarding{raw: data} }

// ID returns the dpay account id.
func (o *Onboarding) ID() int64 { return jsonIntOrZero(o.raw, "id") }

// Ref returns your own reference of the seller.
func (o *Onboarding) Ref() string { return stringOrInt(o.raw, "ref") }

// Channel returns the channel key.
func (o *Onboarding) Channel() string { return stringOrInt(o.raw, "channel") }

// Status returns the onboarding status, preserved verbatim even when unknown.
func (o *Onboarding) Status() OnboardingStatus {
	return OnboardingStatus(stringOrInt(o.raw, "status"))
}

// Raw returns the decoded response object.
func (o *Onboarding) Raw() map[string]any { return o.raw }

// OnboardingDetails is the result of Onboarding.Get.
type OnboardingDetails struct {
	Onboarding
}

// NextAction returns what the seller has to do next, nil when there is nothing.
func (o *OnboardingDetails) NextAction() *NextAction {
	return model(o.raw, "next_action", newNextAction)
}

// Invited returns the people invited to this onboarding, oldest first.
func (o *OnboardingDetails) Invited() []*Invitation { return models(o.raw, "invited", newInvitation) }

// OnboardingFinalization is the result of Onboarding.Finalize: what is missing and
// the next step.
type OnboardingFinalization struct {
	Onboarding
}

// NextAction returns what the seller has to do next, nil when there is nothing.
func (o *OnboardingFinalization) NextAction() *NextAction {
	return model(o.raw, "next_action", newNextAction)
}

// Missing returns the codes of missing data, e.g. bank.account_missing or
// documents.required; empty when complete. The list of codes is open.
func (o *OnboardingFinalization) Missing() []string {
	codes := []string{}
	for _, code := range arrayField(o.raw, "missing") {
		if text, ok := code.(string); ok {
			codes = append(codes, text)
		}
	}
	return codes
}

// IsComplete reports whether nothing is missing.
func (o *OnboardingFinalization) IsComplete() bool {
	missing, ok := o.raw["missing"].([]any)
	return ok && len(missing) == 0
}

// OnboardingRepresentation is the result of Onboarding.UpdateRepresentation.
type OnboardingRepresentation struct {
	Onboarding
}

// RepresentationMode returns solo, co_representative or proxy.
func (o *OnboardingRepresentation) RepresentationMode() string {
	return stringOrInt(o.raw, "representation_mode")
}

// RequiresInvitationOrPOA reports whether other representatives must be invited or a
// power of attorney uploaded.
func (o *OnboardingRepresentation) RequiresInvitationOrPOA() bool {
	return isTrue(o.raw, "requires_invitation_or_poa")
}

// UploadedDocument is the result of Onboarding.UploadDocument.
type UploadedDocument struct {
	Onboarding
}

// DocumentID returns the id of the stored file, e.g. for
// InvitationRequest.PowerOfAttorneyDocumentID. It is not the id of a regulated document.
func (o *UploadedDocument) DocumentID() int64 { return jsonIntOrZero(o.raw, "document_id") }

// AddedBeneficiary is the result of Onboarding.AddBeneficiary.
type AddedBeneficiary struct {
	Onboarding
}

// BeneficiaryUUID returns the id for Onboarding.RemoveBeneficiary. Store it - the API
// does not list beneficiaries.
func (o *AddedBeneficiary) BeneficiaryUUID() string { return stringOrInt(o.raw, "beneficiary_uuid") }

// NextAction is what a seller has to do next.
type NextAction struct {
	raw map[string]any
}

func newNextAction(data map[string]any) *NextAction { return &NextAction{raw: data} }

// Type returns the kind of the step, preserved verbatim even when unknown.
func (a *NextAction) Type() NextActionType { return NextActionType(stringOrInt(a.raw, "type")) }

// Status returns the onboarding status, or a status of its own for the other types.
func (a *NextAction) Status() string { return stringOrInt(a.raw, "status") }

// URL returns the address to open for the seller, empty when there is nothing to open.
// It is a secret link: do not log it.
func (a *NextAction) URL() string { return stringOrInt(a.raw, "url") }

// IsEmbeddable reports whether the address may be opened in an iframe on your
// registered domain.
func (a *NextAction) IsEmbeddable() bool { return isTrue(a.raw, "embeddable") }

// ExpiresAt returns the expiry of the address in ISO 8601, empty when it does not
// expire or there is none.
func (a *NextAction) ExpiresAt() string { return stringOrInt(a.raw, "expires_at") }

// Raw returns the object exactly as the API sent it.
func (a *NextAction) Raw() map[string]any { return a.raw }

// Invitation is an invitation of a representative or a beneficial owner of a company.
type Invitation struct {
	raw map[string]any
}

func newInvitation(data map[string]any) *Invitation { return &Invitation{raw: data} }

// InvitationID returns the id for Invitations.Resend and Invitations.Cancel.
func (i *Invitation) InvitationID() int64 { return jsonIntOrZero(i.raw, "invitation_id") }

// Role returns the role of the invited person.
func (i *Invitation) Role() InvitationRole { return InvitationRole(stringOrInt(i.raw, "role")) }

// ExternalRef returns your own reference of the invitation, empty when it has none.
func (i *Invitation) ExternalRef() string { return stringOrInt(i.raw, "external_ref") }

// HostedURL returns the personal link of the invited person. It contains a secret
// token: do not log it.
func (i *Invitation) HostedURL() string { return stringOrInt(i.raw, "hosted_url") }

// Status returns the invitation status, preserved verbatim even when unknown.
func (i *Invitation) Status() InvitationStatus {
	return InvitationStatus(stringOrInt(i.raw, "status"))
}

// ExpiresAt returns the expiry in ISO 8601.
func (i *Invitation) ExpiresAt() string { return stringOrInt(i.raw, "expires_at") }

// Raw returns the object exactly as the API sent it.
func (i *Invitation) Raw() map[string]any { return i.raw }

// ActivationBank is a bank available for the activation payment or the check of the
// account owner.
type ActivationBank struct {
	raw map[string]any
}

func newActivationBank(data map[string]any) *ActivationBank { return &ActivationBank{raw: data} }

// BankID returns the id for ActivationRequest.BankID and OwnerVerificationRequest.BankID.
func (b *ActivationBank) BankID() string { return stringOrInt(b.raw, "bank_id") }

// BankName returns the name to show.
func (b *ActivationBank) BankName() string { return stringOrInt(b.raw, "bank_name") }

// Logo returns the address of the logo, empty when there is none.
func (b *ActivationBank) Logo() string { return stringOrInt(b.raw, "logo") }

// Country returns the country code, empty when the API sent none.
func (b *ActivationBank) Country() string { return stringOrInt(b.raw, "country") }

// SupportsSenderAccount returns the supports_sender_account flag.
func (b *ActivationBank) SupportsSenderAccount() bool {
	return isTrue(b.raw, "supports_sender_account")
}

// SupportsSoleTraderOnRetail returns the supports_sole_trader_on_retail flag.
func (b *ActivationBank) SupportsSoleTraderOnRetail() bool {
	return isTrue(b.raw, "supports_sole_trader_on_retail")
}

// SupportsRetail reports whether the bank accepts AccountVariantRetail.
func (b *ActivationBank) SupportsRetail() bool { return isTrue(b.raw, "supports_retail") }

// SupportsCompany reports whether the bank accepts AccountVariantCompany.
func (b *ActivationBank) SupportsCompany() bool { return isTrue(b.raw, "supports_company") }

// Raw returns the object exactly as the API sent it.
func (b *ActivationBank) Raw() map[string]any { return b.raw }

// ActivationPayment is the result of Activation.Start.
type ActivationPayment struct {
	raw map[string]any
}

func (p *ActivationPayment) data() map[string]any { return phpObject(p.raw["data"]) }

// RedirectURL returns the address of the bank to open for the seller, empty in the sandbox.
func (p *ActivationPayment) RedirectURL() string { return stringOrInt(p.data(), "redirect_url") }

// Status returns initiated or pending, in the sandbox simulated; the list is open.
func (p *ActivationPayment) Status() string { return stringOrInt(p.data(), "status") }

// Amount returns the price.
func (p *ActivationPayment) Amount() Money { return decimalMoney(p.data(), "amount") }

// Currency returns the currency of the price.
func (p *ActivationPayment) Currency() Currency { return objectCurrency(p.data()) }

// PromoCode returns the promo code used, empty when there is none.
func (p *ActivationPayment) PromoCode() string { return stringOrInt(p.data(), "promo_code") }

// IsSimulated is true in the sandbox: no payment is made and the test account becomes
// active at once.
func (p *ActivationPayment) IsSimulated() bool { return isTrue(p.data(), "simulated") }

// Raw returns the decoded response body.
func (p *ActivationPayment) Raw() map[string]any { return p.raw }

// ActivationStatus is the result of Activation.Status.
type ActivationStatus struct {
	raw map[string]any
}

func (s *ActivationStatus) data() map[string]any { return phpObject(s.raw["data"]) }

// Status returns initiated, pending or done; empty when there is no current attempt
// (also after a rejected or cancelled one).
func (s *ActivationStatus) Status() string { return stringOrInt(s.data(), "status") }

// IsPaid reports whether the activation was paid.
func (s *ActivationStatus) IsPaid() bool { return isTrue(s.data(), "paid") }

// Amount returns the price after the discount.
func (s *ActivationStatus) Amount() Money { return decimalMoney(s.data(), "amount") }

// BaseAmount returns the price without the discount.
func (s *ActivationStatus) BaseAmount() Money { return decimalMoney(s.data(), "base_amount") }

// PromoCode returns the promo code, empty when there is none.
func (s *ActivationStatus) PromoCode() string { return stringOrInt(s.data(), "promo_code") }

// IsPromoApplied reports whether the promo code lowered the price.
func (s *ActivationStatus) IsPromoApplied() bool { return isTrue(s.data(), "promo_applied") }

// Currency returns the currency of the price.
func (s *ActivationStatus) Currency() Currency { return objectCurrency(s.data()) }

// SenderAccountMatch reports whether the payment came from the declared account, nil
// when not known.
func (s *ActivationStatus) SenderAccountMatch() *bool {
	return optionalBool(s.data(), "sender_account_match")
}

// OwnerResult returns pending, match, manual, reject or failed, empty when there is
// none; the list is open.
func (s *ActivationStatus) OwnerResult() string { return stringOrInt(s.data(), "owner_result") }

// IsOwnerConfirmed reports whether the account owner was confirmed.
func (s *ActivationStatus) IsOwnerConfirmed() bool { return isTrue(s.data(), "owner_confirmed") }

// IsActivated reports whether the account is active.
func (s *ActivationStatus) IsActivated() bool { return isTrue(s.data(), "activated") }

// BankID returns the bank of the current attempt, empty when there is none.
func (s *ActivationStatus) BankID() string { return stringOrInt(s.data(), "bank_id") }

// SuggestedVariant returns the account variant to preselect.
func (s *ActivationStatus) SuggestedVariant() AccountVariant {
	return AccountVariant(stringOrInt(s.data(), "suggested_variant"))
}

// Raw returns the decoded response body.
func (s *ActivationStatus) Raw() map[string]any { return s.raw }

// OwnerVerification is the result of Activation.VerifyOwner.
type OwnerVerification struct {
	raw map[string]any
}

// RedirectURL returns the address of the bank to open for the seller.
func (v *OwnerVerification) RedirectURL() string {
	return stringOrInt(phpObject(v.raw["data"]), "redirect_url")
}

// Raw returns the decoded response body.
func (v *OwnerVerification) Raw() map[string]any { return v.raw }

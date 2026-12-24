package dpay

// Typed views of data.object of the events sent only to a dpay Connect partner
// (PartnerEventTypes), parsed by the rules of the other webhook objects.

// Merchant returns data.object as a seller, nil unless the object is a merchant
// (merchant.updated).
func (e *WebhookEvent) Merchant() *MerchantObject {
	if e.ObjectType() != "merchant" {
		return nil
	}
	return &MerchantObject{raw: e.Object()}
}

// Reverification returns data.object as a reverification, nil unless the object
// is a reverification (reverification.submitted).
func (e *WebhookEvent) Reverification() *ReverificationObject {
	if e.ObjectType() != "reverification" {
		return nil
	}
	return &ReverificationObject{raw: e.Object()}
}

// Authorization returns data.object as an authorization, nil unless the object is
// an authorization (authorization.revoked).
func (e *WebhookEvent) Authorization() *AuthorizationObject {
	if e.ObjectType() != "authorization" {
		return nil
	}
	return &AuthorizationObject{raw: e.Object()}
}

// ConnectSellerAgreement returns data.object as a seller agreement, nil unless the
// object is a connect_seller_agreement (connect.seller_agreement.accepted).
func (e *WebhookEvent) ConnectSellerAgreement() *ConnectSellerAgreementObject {
	if e.ObjectType() != "connect_seller_agreement" {
		return nil
	}
	return &ConnectSellerAgreementObject{raw: e.Object()}
}

// Invitation returns data.object as an invitation, nil unless the object is an
// invitation (invitation.*).
func (e *WebhookEvent) Invitation() *InvitationObject {
	if e.ObjectType() != "invitation" {
		return nil
	}
	return &InvitationObject{raw: e.Object()}
}

// PartnerPayout returns data.object as a payout of the partner itself, nil unless
// the object is a partner_payout (partner_payout.*).
func (e *WebhookEvent) PartnerPayout() *PartnerPayoutObject {
	if e.ObjectType() != "partner_payout" {
		return nil
	}
	return &PartnerPayoutObject{raw: e.Object()}
}

// MerchantObject is the merchant object of a merchant.updated event.
type MerchantObject struct {
	raw map[string]any
}

// ID returns your reference of the seller, equal to WebhookEvent.MerchantRef.
func (m *MerchantObject) ID() string { return stringOrInt(m.raw, "id") }

// Status returns the onboarding status, preserved verbatim even when unknown.
func (m *MerchantObject) Status() OnboardingStatus {
	return OnboardingStatus(stringOrInt(m.raw, "status"))
}

// Channel returns the channel key.
func (m *MerchantObject) Channel() string { return stringOrInt(m.raw, "channel") }

// Raw returns the object exactly as the API sent it.
func (m *MerchantObject) Raw() map[string]any { return m.raw }

// ReverificationObject is the reverification object of a reverification.submitted event.
type ReverificationObject struct {
	raw map[string]any
}

// ID returns the reverification id.
func (r *ReverificationObject) ID() string { return stringOrInt(r.raw, "id") }

// Status returns the status, e.g. ReverificationObjectStatusSubmitted.
func (r *ReverificationObject) Status() string { return stringOrInt(r.raw, "status") }

// Raw returns the object exactly as the API sent it.
func (r *ReverificationObject) Raw() map[string]any { return r.raw }

// AuthorizationObject is the authorization object of an authorization.revoked
// event: the seller withdrew all consents. It has no id; the seller is
// WebhookEvent.MerchantRef.
type AuthorizationObject struct {
	raw map[string]any
}

// Status returns the status, e.g. AuthorizationObjectStatusRevoked.
func (a *AuthorizationObject) Status() string { return stringOrInt(a.raw, "status") }

// RevokedAt returns the time of the withdrawal in UTC.
func (a *AuthorizationObject) RevokedAt() string { return stringOrInt(a.raw, "revoked_at") }

// Raw returns the object exactly as the API sent it.
func (a *AuthorizationObject) Raw() map[string]any { return a.raw }

// ConnectSellerAgreementObject is the connect_seller_agreement object of a
// connect.seller_agreement.accepted event.
type ConnectSellerAgreementObject struct {
	raw map[string]any
}

// ID returns the agreement id.
func (a *ConnectSellerAgreementObject) ID() string { return stringOrInt(a.raw, "id") }

// Status returns the status, e.g. ConnectSellerAgreementObjectStatusAccepted.
func (a *ConnectSellerAgreementObject) Status() string { return stringOrInt(a.raw, "status") }

// Channel returns the channel key, which may be empty.
func (a *ConnectSellerAgreementObject) Channel() string { return stringOrInt(a.raw, "channel") }

// AcceptedAt returns the time of the acceptance in UTC.
func (a *ConnectSellerAgreementObject) AcceptedAt() string { return stringOrInt(a.raw, "accepted_at") }

// Raw returns the object exactly as the API sent it.
func (a *ConnectSellerAgreementObject) Raw() map[string]any { return a.raw }

// InvitationObject is the invitation object of an invitation.* event. Decide by the
// event type: invitation.signed usually carries the status completed.
type InvitationObject struct {
	raw map[string]any
}

// ID returns your ExternalRef of the invitation (not Invitation.InvitationID),
// empty when it was created without one.
func (i *InvitationObject) ID() string { return stringOrInt(i.raw, "id") }

// Role returns the role of the invited person.
func (i *InvitationObject) Role() InvitationRole { return InvitationRole(stringOrInt(i.raw, "role")) }

// Status returns the invitation status, preserved verbatim even when unknown.
func (i *InvitationObject) Status() InvitationStatus {
	return InvitationStatus(stringOrInt(i.raw, "status"))
}

// Raw returns the object exactly as the API sent it.
func (i *InvitationObject) Raw() map[string]any { return i.raw }

// PartnerPayoutObject is the partner_payout object of a partner_payout.* event: a
// payout of the partner itself, so the event has no MerchantRef.
type PartnerPayoutObject struct {
	raw map[string]any
}

// ID returns the payout id.
func (p *PartnerPayoutObject) ID() string { return stringOrInt(p.raw, "id") }

// Status returns the payout status, preserved verbatim even when unknown.
func (p *PartnerPayoutObject) Status() PartnerPayoutObjectStatus {
	return PartnerPayoutObjectStatus(stringOrInt(p.raw, "status"))
}

// Currency returns the currency of the amount.
func (p *PartnerPayoutObject) Currency() Currency { return objectCurrency(p.raw) }

// Amount returns the payout amount.
func (p *PartnerPayoutObject) Amount() Money { return objectMoney(p.raw, "amount", p.Currency()) }

// PaidAt returns when the payout was paid, empty otherwise.
func (p *PartnerPayoutObject) PaidAt() string { return stringOrInt(p.raw, "paid_at") }

// Raw returns the object exactly as the API sent it.
func (p *PartnerPayoutObject) Raw() map[string]any { return p.raw }

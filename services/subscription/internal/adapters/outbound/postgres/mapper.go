package postgres

import (
	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/postgres/models"
	"github.com/devcldkai229/glitch/services/subscription/internal/domain/billing"
	"github.com/devcldkai229/glitch/services/subscription/internal/domain/plan"
	"github.com/devcldkai229/glitch/services/subscription/internal/domain/subscription"
	"github.com/devcldkai229/glitch/services/subscription/internal/domain/usage"
)

// PlanToModel maps a domain Plan to a GORM model.
func PlanToModel(p plan.Plan) models.Plan {
	return models.Plan{
		ID:            p.ID,
		Code:          p.Code,
		Name:          p.Name,
		Scope:         string(p.Scope),
		TierRank:      p.TierRank,
		State:         string(p.State),
		BillingPeriod: string(p.BillingPeriod),
		PriceMinor:    p.PriceMinor,
		Currency:      p.Currency,
		TrialDays:     p.TrialDays,
		EffectiveFrom: p.EffectiveFrom,
		EffectiveTo:   p.EffectiveTo,
		CreatedAt:     p.CreatedAt,
		UpdatedAt:     p.UpdatedAt,
		Version:       p.Version,
	}
}

// PlanFromModel maps a GORM model to a domain Plan.
func PlanFromModel(m models.Plan) plan.Plan {
	return plan.Plan{
		ID:            m.ID,
		Code:          m.Code,
		Name:          m.Name,
		Scope:         plan.Scope(m.Scope),
		TierRank:      m.TierRank,
		State:         plan.State(m.State),
		BillingPeriod: plan.BillingPeriod(m.BillingPeriod),
		PriceMinor:    m.PriceMinor,
		Currency:      m.Currency,
		TrialDays:     m.TrialDays,
		EffectiveFrom: m.EffectiveFrom,
		EffectiveTo:   m.EffectiveTo,
		CreatedAt:     m.CreatedAt,
		UpdatedAt:     m.UpdatedAt,
		Version:       m.Version,
	}
}

// PlanVersionToModel maps a domain plan Version to a GORM model.
func PlanVersionToModel(v plan.Version) models.PlanVersion {
	return models.PlanVersion{
		ID:           v.ID,
		PlanID:       v.PlanID,
		Revision:     v.Revision,
		ValidFrom:    v.ValidFrom,
		ValidTo:      v.ValidTo,
		FeaturesJSON: v.FeaturesJSON,
		Checksum:     v.Checksum,
		CreatedAt:    v.CreatedAt,
	}
}

// PlanVersionFromModel maps a GORM model to a domain plan Version.
func PlanVersionFromModel(m models.PlanVersion) plan.Version {
	return plan.Version{
		ID:           m.ID,
		PlanID:       m.PlanID,
		Revision:     m.Revision,
		ValidFrom:    m.ValidFrom,
		ValidTo:      m.ValidTo,
		FeaturesJSON: m.FeaturesJSON,
		Checksum:     m.Checksum,
		CreatedAt:    m.CreatedAt,
	}
}

// PlanEntitlementToModel maps a domain plan Entitlement to a GORM model.
func PlanEntitlementToModel(e plan.Entitlement) models.PlanEntitlement {
	var quotaPeriod *string
	if e.QuotaPeriod != nil {
		s := string(*e.QuotaPeriod)
		quotaPeriod = &s
	}
	var overage *string
	if e.OveragePolicy != nil {
		s := string(*e.OveragePolicy)
		overage = &s
	}
	return models.PlanEntitlement{
		ID:            e.ID,
		PlanVersionID: e.PlanVersionID,
		FeatureKey:    e.FeatureKey,
		IsEnabled:     e.IsEnabled,
		QuotaLimit:    e.QuotaLimit,
		QuotaPeriod:   quotaPeriod,
		Dimension:     e.Dimension,
		OveragePolicy: overage,
		CreatedAt:     e.CreatedAt,
		UpdatedAt:     e.UpdatedAt,
		Version:       e.Version,
	}
}

// PlanEntitlementFromModel maps a GORM model to a domain plan Entitlement.
func PlanEntitlementFromModel(m models.PlanEntitlement) plan.Entitlement {
	var quotaPeriod *plan.QuotaPeriod
	if m.QuotaPeriod != nil {
		p := plan.QuotaPeriod(*m.QuotaPeriod)
		quotaPeriod = &p
	}
	var overage *plan.OveragePolicy
	if m.OveragePolicy != nil {
		p := plan.OveragePolicy(*m.OveragePolicy)
		overage = &p
	}
	return plan.Entitlement{
		ID:            m.ID,
		PlanVersionID: m.PlanVersionID,
		FeatureKey:    m.FeatureKey,
		IsEnabled:     m.IsEnabled,
		QuotaLimit:    m.QuotaLimit,
		QuotaPeriod:   quotaPeriod,
		Dimension:     m.Dimension,
		OveragePolicy: overage,
		CreatedAt:     m.CreatedAt,
		UpdatedAt:     m.UpdatedAt,
		Version:       m.Version,
	}
}

// SubscriptionToModel maps a domain Subscription to a GORM model.
func SubscriptionToModel(s subscription.Subscription) models.Subscription {
	return models.Subscription{
		ID:                      s.ID,
		SubscriberType:          string(s.SubscriberType),
		SubscriberID:            s.SubscriberID,
		PlanVersionID:           s.PlanVersionID,
		Status:                  string(s.Status),
		GraceUntil:              s.GraceUntil,
		StartedAt:               s.StartedAt,
		CurrentPeriodStart:      s.CurrentPeriodStart,
		CurrentPeriodEnd:        s.CurrentPeriodEnd,
		CancelAtPeriodEnd:       s.CancelAtPeriodEnd,
		CanceledAt:              s.CanceledAt,
		TrialEnd:                s.TrialEnd,
		ProviderCustomerRef:     s.ProviderCustomerRef,
		ProviderSubscriptionRef: s.ProviderSubscriptionRef,
		BillingEpoch:            s.BillingEpoch,
		NextTransitionAt:        s.NextTransitionAt,
		ScheduledPlanVersionID:  s.ScheduledPlanVersionID,
		CreatedAt:               s.CreatedAt,
		UpdatedAt:               s.UpdatedAt,
		Version:                 s.Version,
	}
}

// SubscriptionFromModel maps a GORM model to a domain Subscription.
func SubscriptionFromModel(m models.Subscription) subscription.Subscription {
	return subscription.Subscription{
		ID:                      m.ID,
		SubscriberType:          subscription.SubscriberType(m.SubscriberType),
		SubscriberID:            m.SubscriberID,
		PlanVersionID:           m.PlanVersionID,
		Status:                  subscription.Status(m.Status),
		GraceUntil:              m.GraceUntil,
		StartedAt:               m.StartedAt,
		CurrentPeriodStart:      m.CurrentPeriodStart,
		CurrentPeriodEnd:        m.CurrentPeriodEnd,
		CancelAtPeriodEnd:       m.CancelAtPeriodEnd,
		CanceledAt:              m.CanceledAt,
		TrialEnd:                m.TrialEnd,
		ProviderCustomerRef:     m.ProviderCustomerRef,
		ProviderSubscriptionRef: m.ProviderSubscriptionRef,
		BillingEpoch:            m.BillingEpoch,
		NextTransitionAt:        m.NextTransitionAt,
		ScheduledPlanVersionID:  m.ScheduledPlanVersionID,
		CreatedAt:               m.CreatedAt,
		UpdatedAt:               m.UpdatedAt,
		Version:                 m.Version,
	}
}

// UsagePeriodToModel maps a domain usage Period to a GORM model.
func UsagePeriodToModel(p usage.Period) models.UsagePeriod {
	return models.UsagePeriod{
		ID:             p.ID,
		SubscriberType: string(p.SubscriberType),
		SubscriberID:   p.SubscriberID,
		FeatureKey:     p.FeatureKey,
		PeriodStart:    p.PeriodStart,
		PeriodEnd:      p.PeriodEnd,
		Consumed:       p.Consumed,
		Reserved:       p.Reserved,
		HardLimit:      p.HardLimit,
		CounterVersion: p.CounterVersion,
		CreatedAt:      p.CreatedAt,
		UpdatedAt:      p.UpdatedAt,
		Version:        p.Version,
	}
}

// UsagePeriodFromModel maps a GORM model to a domain usage Period.
func UsagePeriodFromModel(m models.UsagePeriod) usage.Period {
	return usage.Period{
		ID:             m.ID,
		SubscriberType: usage.SubscriberType(m.SubscriberType),
		SubscriberID:   m.SubscriberID,
		FeatureKey:     m.FeatureKey,
		PeriodStart:    m.PeriodStart,
		PeriodEnd:      m.PeriodEnd,
		Consumed:       m.Consumed,
		Reserved:       m.Reserved,
		HardLimit:      m.HardLimit,
		CounterVersion: m.CounterVersion,
		CreatedAt:      m.CreatedAt,
		UpdatedAt:      m.UpdatedAt,
		Version:        m.Version,
	}
}

// InvoiceToModel maps a domain billing Invoice to a GORM model.
func InvoiceToModel(i billing.Invoice) models.Invoice {
	return models.Invoice{
		ID:             i.ID,
		SubscriberType: string(i.SubscriberType),
		SubscriberID:   i.SubscriberID,
		SubscriptionID: i.SubscriptionID,
		InvoiceNumber:  i.InvoiceNumber,
		Status:         string(i.Status),
		PeriodStart:    i.PeriodStart,
		PeriodEnd:      i.PeriodEnd,
		SubtotalMinor:  i.SubtotalMinor,
		TaxMinor:       i.TaxMinor,
		TotalMinor:     i.TotalMinor,
		Currency:       i.Currency,
		IssuedAt:       i.IssuedAt,
		DueAt:          i.DueAt,
		PaidAt:         i.PaidAt,
		CreatedAt:      i.CreatedAt,
		UpdatedAt:      i.UpdatedAt,
		Version:        i.Version,
	}
}

// InvoiceFromModel maps a GORM model to a domain billing Invoice.
func InvoiceFromModel(m models.Invoice) billing.Invoice {
	return billing.Invoice{
		ID:             m.ID,
		SubscriberType: billing.SubscriberType(m.SubscriberType),
		SubscriberID:   m.SubscriberID,
		SubscriptionID: m.SubscriptionID,
		InvoiceNumber:  m.InvoiceNumber,
		Status:         billing.InvoiceStatus(m.Status),
		PeriodStart:    m.PeriodStart,
		PeriodEnd:      m.PeriodEnd,
		SubtotalMinor:  m.SubtotalMinor,
		TaxMinor:       m.TaxMinor,
		TotalMinor:     m.TotalMinor,
		Currency:       m.Currency,
		IssuedAt:       m.IssuedAt,
		DueAt:          m.DueAt,
		PaidAt:         m.PaidAt,
		CreatedAt:      m.CreatedAt,
		UpdatedAt:      m.UpdatedAt,
		Version:        m.Version,
	}
}

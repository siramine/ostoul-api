# Rental model

```
RentalCustomer
  id, tenant_id
  name, phone, id_number?

RentalAgreement
  id, tenant_id
  customer_id, vehicle_id
  status: draft|active|returned|overdue|stolen
  checkout_at?, return_at?, due_at?
  odometer_out?, odometer_in?
  energy_out?, energy_in?

RentalDamage
  id, agreement_id
  description, photo_key?
```

Rental is a yard-oriented workflow: checkout/return with photos, overdue/stolen detection, and optional immobilize on stolen vehicles.

Related: [vehicle-rental](../features/vehicle-rental.md) · [renter-history](../features/renter-history.md)

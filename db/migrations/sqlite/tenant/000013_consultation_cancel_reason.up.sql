-- Why a consultation was cancelled (POST /consultations/{id}/cancel).
ALTER TABLE consultations ADD COLUMN cancel_reason VARCHAR(255);

# Where personal data is kept

Some countries want the personal data of their people to stay inside the country. What each one wants is in
*Countries* (`NONE`, `IN_COUNTRY`, `REGION`, or not reviewed).

A LIVE payment from a country goes on only when one of these is true:

| The country's rule | Needed |
|---|---|
| `NONE` | nothing |
| `IN_COUNTRY` or `REGION` | the main database is in a place the rule allows, and `DATA_STORED_IN` names the country; **or** the country has a database of its own, `PII_REGION_<country>` |
| not reviewed | the payment is refused until it is reviewed |

Otherwise the payment is refused with `data_residency`, and the phone number and IP address are deleted from it at once.

## A database in the country

Set the same address for payment-service and compliance-service, as a secret:

```sh
PII_REGION_KE=postgresql://easypay:...@db.example.co.ke:5432/easypay_personal?sslmode=require
```

On AWS, add the secret's ARN to `service_secret_arns` as `PII_REGION_KE`. The services create their one table
(`pii_values`) when they start. They refuse to start when a named database does not answer.

| Data of a payer from that country | Where |
|---|---|
| Phone number | Their country. Read again only to ask the wallet and to check the payment |
| Name, birth date, address, ID number, and the matches with sanction lists | Their country |
| IP address | Nowhere; it is used for the risk check and not stored |
| Amounts, status, references, partner's answers | Main database |
| A keyed fingerprint of the person, to count payments per person | Main database. It cannot be turned back without the key, but many laws still count it as personal data: **ask the licensee** |

Values are encrypted before they leave us, so the database in the country never holds readable data, and neither
copy is of use without `PII_ENCRYPTION_KEY`.

Retention is the same as for the main database: phone numbers 90 days after their last use, payer details for the country's
number of days after the case is closed.

**When the country's database is down**, payments from that country are refused before anything is collected, and those
under way continue. Nothing is stored here instead.

## Limits

- The services that read the data run in our region. A law that forbids *processing* abroad, not only storing, needs the
  whole stack in the country (then use `DATA_STORED_IN`).
- Merchants' own documents and representatives are in merchant-service, in the main region.
- Moving a country that already has payments: old values stay where they are until their retention ends.
- Back up each country's database in that country. The restore drill does not cover it.

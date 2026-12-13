# Sample statements

**Made up.** They are not from any partner or bank and contain no real accounts. They are written after the usual layout of each kind of partner, so that the parser and the account formats can be tried before real files arrive. Before an account goes LIVE, ask the partner for a real statement and correct its format.

| File | Kind |
| --- | --- |
| `telebirr_et.csv`, `cbebirr_et.csv` | Ethiopian wallets |
| `mpesa_ke.csv` | M-Pesa pay bill: three rows before the header, charges on rows of their own |
| `mtn_momo_gh.csv` | MTN MoMo |
| `orange_money_sn.csv` | French headers, `;` between columns, no decimals (XOF) |
| `bank_transfer_ng.csv` | Nigerian bank account with NIP transfers |
| `bank_of_abyssinia_et.mt940` | MT940 |
| `correspondent_bank_usd.camt053.xml` | camt.053 |
| `papss_member_bank_kes.camt054.xml` | camt.054 |

`formats.json` has the currency and the format of each account, ready to paste in "Accounts". MT940 and camt files need no columns. `statement_test.go` reads every file.

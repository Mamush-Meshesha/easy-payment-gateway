#!/usr/bin/env python3
"""Rebuilds rules.json and testdata/samples.json from Google's libphonenumber
(Apache-2.0). Run it from this folder, review the diff, then run the tests:

    python3 update_rules.py && go test ./...

Two things are decided here and not taken from libphonenumber: OVERRIDES, where
its pattern is too loose to send money on, and WALLETS, which wallet belongs to
which operator. Review WALLETS when an operator is sold or renamed.
"""
import json
import re
import urllib.request
import xml.etree.ElementTree as ET

SOURCE = "https://raw.githubusercontent.com/google/libphonenumber/master/resources/"
COUNTRIES = "../../services/routing-service/internal/engine/countries.json"

OVERRIDES = {
    # libphonenumber still lists the numbers used before the 2019 renumbering.
    "GA": {"trunk": "0", "mobile": r"(?:7[467]\d|6(?:0[0-4]|10|[256]\d))\d{5}", "sample": "66031234"},
    # libphonenumber also lists 5 to 8 digit service numbers.
    "ZA": {"mobile": r"(?:[67]\d|8[1-4])\d{7}"},
}

# Operator name in libphonenumber → wallet scheme. Operators without a wallet of
# their own are left out.
WALLETS = {
    "AO": {"UNITEL": "unitel_money_ao", "Africell": "afrimoney_ao"},
    "BF": {"Orange": "orange_money_bf", "Moov Africa": "moov_money_bf"},
    "BI": {"Lumitel": "lumicash_bi", "Leo": "ecocash_bi"},
    "BJ": {"MTN": "mtn_momo_bj", "Moov": "moov_money_bj", "Celtiis": "celtiis_cash_bj"},
    "BW": {"Orange": "orange_money_bw", "Mascom": "myzaka_bw", "BTC Mobile": "smega_bw"},
    "CD": {"Vodacom": "mpesa_cd", "Airtel": "airtel_money_cd", "Orange": "orange_money_cd", "Africell": "afrimoney_cd"},
    "CF": {"Orange": "orange_money_cf"},
    "CG": {"MTN": "mtn_momo_cg", "Airtel": "airtel_money_cg"},
    "CI": {"Orange": "orange_money_ci", "MTN": "mtn_momo_ci", "Moov": "moov_money_ci"},
    "CM": {"MTN Cameroon": "mtn_momo_cm", "Orange": "orange_money_cm"},
    "DJ": {"Evatis": "d_money_dj"},
    "EG": {"Vodafone": "vodafone_cash_eg", "Orange": "orange_cash_eg", "Etisalat": "etisalat_cash_eg", "TE": "we_pay_eg"},
    "ET": {"Ethio Telecom": "telebirr_et", "Safaricom": "mpesa_et"},
    "GA": {"Airtel": "airtel_money_ga", "Moov": "moov_money_ga", "Libertis": "moov_money_ga"},
    "GH": {"MTN": "mtn_momo_gh", "Telecel": "telecel_cash_gh", "at": "at_money_gh"},
    "GM": {"Africell": "afrimoney_gm", "QCell": "qmoney_gm"},
    "GN": {"Orange": "orange_money_gn", "Areeba": "mtn_momo_gn"},
    "GW": {"Orange": "orange_money_gw"},
    "KE": {"Safaricom": "mpesa_ke", "Airtel": "airtel_money_ke", "Telkom": "tkash_ke"},
    "KM": {"Comores Telecom": "huri_money_km", "TELCO": "mvola_km"},
    "LR": {"Lonestar Cell": "mtn_momo_lr", "Orange": "orange_money_lr"},
    "LS": {"Vodacom Lesotho (Pty) Ltd": "mpesa_ls", "Econet Ezi-Cel Lesotho": "ecocash_ls"},
    "MA": {"Orange": "orange_money_ma", "Maroc Telecom": "mt_cash_ma", "Inwi": "inwi_money_ma"},
    "MG": {"Yas": "mvola_mg", "Orange": "orange_money_mg", "Airtel": "airtel_money_mg"},
    "ML": {"Orange": "orange_money_ml", "Sotelma": "moov_money_ml"},
    "MW": {"Airtel": "airtel_money_mw", "TNM": "tnm_mpamba_mw"},
    "MZ": {"Vodacom": "mpesa_mz", "Movitel": "emola_mz", "mcel": "mkesh_mz"},
    "NE": {"Airtel": "airtel_money_ne", "Moov": "moov_money_ne"},
    "NG": {"MTN": "mtn_momo_ng", "Airtel": "smartcash_ng"},
    "RW": {"MTN": "mtn_momo_rw", "Airtel": "airtel_money_rw"},
    "SC": {"Airtel": "airtel_money_sc"},
    "SL": {"Orange": "orange_money_sl", "Africell": "afrimoney_sl", "QCELL": "qmoney_sl"},
    "SN": {"Orange": "orange_money_sn", "Yas": "mixx_sn", "Expresso": "emoney_sn"},
    "SO": {"Hormuud": "evc_plus_so", "Telesom": "zaad_so", "Golis Telecom": "sahal_so", "Somtel": "edahab_so"},
    "SS": {"MTN": "mtn_momo_ss"},
    "SZ": {"Swazi MTN": "mtn_momo_sz"},
    "TD": {"Airtel": "airtel_money_td", "Moov": "moov_money_td"},
    "TG": {"Togo Telecom": "mixx_tg", "Moov": "moov_money_tg"},
    "TZ": {"Vodacom": "mpesa_tz", "Airtel": "airtel_money_tz", "Yas": "mixx_tz", "Viettel": "halopesa_tz", "Tanzania Telecom": "tpesa_tz"},
    "UG": {"MTN": "mtn_momo_ug", "Airtel": "airtel_money_ug"},
    "ZM": {"MTN": "mtn_momo_zm", "Airtel": "airtel_money_zm", "ZAMTEL": "zamtel_money_zm"},
    "ZW": {"Econet": "ecocash_zw", "Net*One": "onemoney_zw", "Telecel": "telecash_zw"},
}


def fetch(path):
    with urllib.request.urlopen(SOURCE + path, timeout=60) as r:
        return r.read().decode()


def squash(node, tag):
    return "".join(node.find(tag).text.split())


def main():
    territories = {t.get("id"): t for t in ET.fromstring(fetch("PhoneNumberMetadata.xml")).iter("territory")}
    with open(COUNTRIES) as f:
        countries = sorted(json.load(f), key=lambda c: c["iso2"])

    rules, samples = {}, {}
    for c in countries:
        iso, code, t = c["iso2"], c["phoneCode"], territories[c["iso2"]]
        if t.get("countryCode") != code:
            raise SystemExit(f"{iso}: calling code {code} differs from libphonenumber")
        o, mobile = OVERRIDES.get(iso, {}), t.find("mobile")
        pattern = o.get("mobile") or squash(mobile, "nationalNumberPattern")
        rule = {"code": code, "trunk": o.get("trunk", t.get("nationalPrefix") or ""), "mobile": pattern,
                "example": o.get("sample") or squash(mobile, "exampleNumber")}

        names, wallets = WALLETS.get(iso, {}), {}
        if names:
            for line in fetch(f"carrier/en/{code}.txt").splitlines():
                prefix, _, operator = line.partition("|")
                if operator in names and not line.startswith("#"):
                    wallets.setdefault(names[operator], []).append(prefix[len(code):])
            lost = set(names.values()) - set(wallets)
            if lost:
                raise SystemExit(f"{iso}: libphonenumber no longer has an operator for {sorted(lost)}")
            rule["wallets"] = {k: sorted(v) for k, v in sorted(wallets.items())}
        rules[iso] = rule

        samples[iso] = {"mobile": rule["example"]}
        landline = squash(t.find("fixedLine"), "exampleNumber")
        if not re.fullmatch(pattern, landline):
            samples[iso]["landline"] = landline

    for path, data in (("rules.json", rules), ("testdata/samples.json", samples)):
        with open(path, "w") as f:
            f.write("{\n" + ",\n".join(f"  {json.dumps(k)}: {json.dumps(v)}" for k, v in data.items()) + "\n}\n")


if __name__ == "__main__":
    main()

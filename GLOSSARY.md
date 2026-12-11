# Glossary

- **Business**: A venue (restaurant, bar, bakery, cafe, dessert shop) in Beli, identified by an integer `business_id` and linked to Google Maps via `place_id`.
- **Category**: Beli's 3-letter venue category code (`RES`, `BAR`, `COF`, `DES`, `BAK`).
- **Note**: Free-form user review text stored in Beli's EAV text layer (`field__name=NOTES`); active entries have `end_dt == null`.
- **Photo**: A user-uploaded venue photo record from `/api/user-business-photos/`, carrying full-resolution URLs, caption (`description`), and `favorite_dish` flag.
- **Place ID**: Google Maps unique venue identifier (`ChIJ...`) used to construct direct write-review links (`https://search.google.com/local/writereview?placeid=<id>`).
- **Ranking**: A user's scored venue entry in a category, including Beli's 0-10 `score`, visit dates, and embedded `Business`.
- **Review Kit**: The exported local directory containing `export.json`, `reviews.csv`, `gmaps-helper.html`, and per-venue `photos/` folders.

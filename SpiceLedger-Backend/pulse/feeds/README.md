Drop authorised grade-level CSV feeds here (mounted read-only into the Pulse container at /app/feeds).

Header: `date,auctioneer,grade,size,quantity_sold,price[,min_price,max_price,lots]`

Only genuine grade-level transaction data belongs here. Grades are matched to existing Control grades
through `pulse_grade_mappings` (migration-controlled) or an exact Control grade name; anything else is
reported as unmapped and never published.

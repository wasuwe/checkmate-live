-- โกะ: เหตุผลการจบเกมเพิ่มอีกหนึ่งแบบ
--   score = ทั้งสองฝ่ายผ่านติดกันแล้วนับพื้นที่ (หรือวางครบจำนวนตาสูงสุด)

alter table games drop constraint games_reason_check;
alter table games
    add constraint games_reason_check
    check (reason in ('checkmate', 'resign', 'timeout', 'draw', 'stalemate', 'abandon', 'count', 'wipeout', 'blocked', 'score'));

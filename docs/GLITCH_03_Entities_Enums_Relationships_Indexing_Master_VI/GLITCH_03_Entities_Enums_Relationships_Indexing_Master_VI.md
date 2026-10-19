> **CANDIDATE DESIGN / AMENDMENTS — 2026-10-19**
> [Accepted ADRs](../architecture/architecture-decisions.md) quyết định target: independent Go services; Community sở hữu channels/RBAC; PostgreSQL ownership theo context; AWS Cognito User Pools là IdP duy nhất, không dùng Keycloak (GL-ADR-001/002/007/019).
> Bản Markdown đã hiệu chỉnh ownership, provider, candidate outbox/media indexes và các khẳng định hiệu năng; Word gốc giữ nguyên làm nguồn lịch sử. Chưa có physical schema/migration hoặc benchmark được chứng minh từ các ví dụ này.
> [Design review](../database/design-review.md) ghi corrections, alias ARCH-AP/DB-AP và decision gates. ADR-018 cùng các product policy còn Open không được coi là Accepted vì tài liệu này được sửa.

GLITCH

DATABASE / ENTITY / INDEX DESIGN

Per bounded context · Full attributes · Enums · Relationships · Access Patterns · PostgreSQL + ELK + AI/ML

Bản thiết kế bổ sung cho GLITCH Architecture Blueprint v1.0 và Features/FR/NFR v1.0 (13/10/2026). Các entity dưới đây là schema đề xuất mới, KHÔNG phải bảng đã tồn tại trong hai file gốc.

PHÂN TÁCH CÔNG NGHỆ: local/on-prem = PostgreSQL + Redis + Elasticsearch/Logstash/Kibana (ELK), MinIO, Python ML (thêm theo use case); authentication dùng AWS Cognito User Pools duy nhất. Offline JWT/JWKS fixtures chỉ dành cho tests cô lập; đăng nhập thật cần cloud approval riêng. AWS workload hosting là lộ trình có điều kiện. Elasticsearch là search projection, không phải source of truth. ELK logs và product search nên dùng index/data-stream, privileges và retention khác nhau.
# **0. Phạm vi, nguyên tắc và ký pháp**
- Source grounding: baseline gốc mô tả 10 bounded contexts, 130 FR/30 NFR, 50K HTTP RPS read-heavy và SLO 99.99% có điều kiện. Packaging 5 deployables local đã được thay bằng independent services theo GL-ADR-001; số context không quyết định số deployables. Schema ở đây là đề xuất, các chỉ số chưa được đo.
- UUID dùng UUIDv7 (hoặc UUID ngẫu nhiên với phép đo) cho business IDs; timestamptz UTC; numeric cho tiền/quota, bigint cho counter; status enum kết hợp CHECK constraints; metadata jsonb chỉ cho thuộc tính mở rộng không query chủ đạo.
- Mỗi context sở hữu schema/credentials riêng; FK thật chỉ trong một schema ownership. Cross-context ID là tham chiếu logic, async events + read projections, không cross-service join hoặc cascade.
- Dùng created\_at/updated\_at/version cho mutable aggregates; deleted\_at và tombstone có chính sách retention, không ngầm hard-delete. Event/outbox/inbox lưu schema\_version + causal identity.
- Index được biện minh bằng WHERE/JOIN/ORDER BY, selectivity, cardinality, write cost, index size và EXPLAIN (ANALYZE, BUFFERS). Đây là recommendations phải xác thực qua dữ liệu sinh và benchmark.
# **1. Logical bounded contexts / deployables**

|**Context**|**Primary store**|**Primary focus**|
| :- | :- | :- |
|**01 Identity & User Profile**|PostgreSQL owner schema|6 entity tables|
|**02 Community & Access**|PostgreSQL owner schema|12 entity tables|
|**03 Messaging**|PostgreSQL owner schema|13 entity tables|
|**04 Subscription & Entitlement**|PostgreSQL owner schema|12 entity tables|
|**05 Trust & Safety / AI Moderation**|PostgreSQL owner schema|10 entity tables|
|**06 Search & Knowledge / ELK / RAG**|PostgreSQL owner schema + ELK read index|7 entity tables|
|**07 Discovery & Recommendation**|PostgreSQL owner schema|9 entity tables|
|**08 Media Control (OME)**|PostgreSQL owner schema|6 entity tables|
|**09 Automation & Notification**|PostgreSQL owner schema|7 entity tables|
|**10 Analytics & ML Data Products**|PostgreSQL owner schema|16 entity tables|

Shared infrastructure tables: mỗi write-owning schema sử dụng outbox\_events, consumer\_inbox và aggregate\_migration\_state (từng schema), không một shared cross-domain transaction bus. Realtime Gateway lưu presence/connection registry ephemeral Redis, không tạo durable WS sessions per socket trong PostgreSQL.
# **2. Master Entity Dictionary — per bounded context**
## **01 Identity & User Profile**
6 entities. Field format: attribute / PostgreSQL type / ý nghĩa. Nullable phải được quyết định bởi state machine; các optional được diễn giải trong column description, không coi tất cả NOT NULL.
### **1. user\_profiles**
Platform user identity; OIDC subject never mutable

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**oidc\_issuer**|text|OIDC provider URL|
|**oidc\_subject**|text|Stable provider subject|
|**handle**|text|Public username|
|**handle\_normalized**|text|Casefolded unique handle|
|**display\_name**|varchar(100)|Presentation|
|**bio**|text|Sanitized description|
|**avatar\_object\_key**|text|Media object ref|
|**locale**|varchar(16)|BCP47|
|**timezone**|varchar(64)|IANA timezone|
|**status**|user\_status|Account state|
|**status\_reason**|text|Internal reason|
|**status\_changed\_at**|timestamptz|When changed|
|**last\_seen\_at**|timestamptz|Approximate|
|**profile\_visibility**|visibility|Public profile setting|
|**deleted\_at**|timestamptz|Deletion lifecycle|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: user\_preferences/user\_topic\_interests 1:N

Indexes (candidate DDL): UNIQUE(oidc\_issuer,oidc\_subject); UNIQUE(handle\_normalized) WHERE deleted\_at IS NULL

**1. Identity key và access pattern DB-AP-01**

AWS Cognito User Pools là IdP duy nhất theo GL-ADR-019. `oidc_issuer` là issuer của đúng User Pool được cấu hình, dạng `https://cognito-idp.<region>.amazonaws.com/<userPoolId>`; `oidc_subject` là `sub` đã xác thực. Đây là mẫu URL, không xác nhận một pool hay region đã tồn tại. Không dùng domain trang đăng nhập thay issuer.

Cặp `(oidc_issuer, oidc_subject)` bảo vệ uniqueness khi provision profile đồng thời. Cùng một provider có thể có các pool riêng theo môi trường; không suy ra account linking hoặc quyền tin nhiều issuer. Verifier chỉ tin pool đã cấu hình. Danh tính OIDC khác GLITCH user ID và display handle; schema không lưu mật khẩu IdP.

Sau khi xác thực token, truy vấn candidate:

```sql
SELECT id, handle, status
FROM identity.user_profiles
WHERE oidc_issuer = $1 AND oidc_subject = $2;
```

`UNIQUE(oidc_issuer, oidc_subject)` bảo vệ invariant và có thể phục vụ lookup. Chọn thứ tự cột từ query shape; không kết luận issuer-first luôn ít I/O hơn subject-first khi cả hai đều có điều kiện equality. Khi chỉ lọc cột sau, PostgreSQL 18 có thể dùng skip scan nếu planner đánh giá phù hợp; không áp dụng kết luận đó cho mọi phiên bản/dataset. Xác nhận trên runtime được pin trong ADR-018, chưa chọn PostgreSQL 18 chỉ vì ví dụ này. [PostgreSQL — multicolumn indexes](https://www.postgresql.org/docs/18/indexes-multicolumn.html).

**2. Candidate partial unique index cho handle**

`UNIQUE(handle_normalized) WHERE deleted_at IS NULL` chỉ ràng buộc các row thỏa predicate. Ví dụ lookup tương ứng:

```sql
SELECT id, display_name
FROM identity.user_profiles
WHERE handle_normalized = $1 AND deleted_at IS NULL;
```

Đây là candidate phụ thuộc policy, chưa phê duyệt tái sử dụng username sau deletion. Cần chốt normalization/casefold/collation, reserved names và retention trước migration; normalization không tự loại bỏ mọi hình thức mạo danh. Xem decision gates trong [Design review](../database/design-review.md).

Index không bảo đảm latency hoặc kích thước cụ thể. Đo tỷ lệ active/deleted rows, kích thước index, cache state và workload; bỏ các suy luận chưa đo như “giảm 40–70%”, “luôn nằm trong RAM”, “chỉ còn hai tầng B-tree” hoặc “lookup dưới 1 ms”.

**3. Bằng chứng cần có trước tối ưu**

| Hạng mục | Điều kiện và đánh đổi | Evidence cần thu thập |
|---|---|---|
| Index/heap I/O | Covering index tăng chi phí ghi và dung lượng; index-only scan còn phụ thuộc MVCC visibility map | `EXPLAIN (ANALYZE, BUFFERS)`, heap fetches, warm/cold cache |
| HOT updates | Cần đủ chỗ trên heap page và đáp ứng điều kiện về indexed columns; không tự xảy ra chỉ vì query cập nhật timestamp | Update workload và tỷ lệ HOT updates thực tế |
| Latency/throughput | P99 ≤5 ms cho lookup là giả thuyết chưa đo; không suy ra API P99 ≤300 ms hoặc 50K RPS | Phiên bản DB, dataset/cardinality, hardware, concurrency, p50/p95/p99, errors, lock waits |

Nguồn cho các điều kiện cơ chế: [index-only scans](https://www.postgresql.org/docs/18/indexes-index-only-scans.html), [HOT updates](https://www.postgresql.org/docs/18/storage-hot.html). Chưa chạy benchmark hay SQL trong thay đổi tài liệu này.

Invariants / constraints: No password or raw OIDC refresh token

Access patterns: find profile by subject; resolve handle
### **2. user\_preferences**
Security/privacy and notification settings

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**user\_id**|uuid FK|Owner|
|**allow\_dm**|boolean|DM setting|
|**allow\_mentions**|boolean|Mention setting|
|**allow\_discovery**|boolean|Recommendation opt-in|
|**allow\_behavior\_tracking**|boolean|Event collection consent|
|**allow\_ai\_features**|boolean|RAG/AI consent|
|**allow\_model\_training**|boolean|Separate training consent|
|**safety\_filter\_level**|smallint|0-3|
|**notify\_push**|boolean|Default channel|
|**notify\_email**|boolean|Default channel|
|**digest\_frequency**|digest\_frequency|Delivery preference|
|**privacy\_policy\_version**|text|Consent context|
|**consent\_updated\_at**|timestamptz|Audit consent|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: user\_profiles 1:1

Indexes (candidate DDL): UNIQUE(user\_id)

Invariants / constraints: Default behavior consent false

Access patterns: load privacy by user
### **3. user\_topic\_interests**
Explicit topic signals

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**user\_id**|uuid FK|Owner|
|**topic\_key**|varchar(100)|Controlled topic taxonomy|
|**weight**|numeric(5,4)|Explicit strength|
|**source**|interest\_source|Explicit/imported|
|**captured\_at**|timestamptz|Timestamp|
|**expires\_at**|timestamptz|Optional stale signal|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Bảng user\_topic\_interests thuộc Bounded Context **01 Identity & User Profile**. Nhiệm vụ cốt lõi của bảng này là **lưu trữ các tín hiệu chủ đề sở thích do chính người dùng chủ động lựa chọn (Explicit Topic Signals)** nhằm giải quyết bài toán khởi đầu lạnh (Cold-Start Problem) cho hệ thống gợi ý cộng đồng. 

\


**1. Bảng này sinh ra để làm gì? (Business & Technical Purpose)**

- **Giải quyết bài toán Cold-Start (Người dùng mới):** Khi một thành viên vừa đăng ký tài khoản, họ chưa có bất kỳ dữ liệu hành vi nào (chưa chat, chưa bấm click hay tham gia server nào). Tại màn hình Onboarding, hệ thống cho người dùng chọn các chủ đề quan tâm (ví dụ: *Công nghệ, Game, Âm nhạc*). Bảng này lưu lại các lựa chọn đó để chuyển sang Context **07 Discovery & Recommendation** tạo ra danh sách gợi ý cộng đồng ban đầu. 

- **Minh bạch và tôn trọng quyền riêng tư (Explicit vs Implicit):**

\


- Đây là dữ liệu **người dùng tự khai báo (Explicit)**, không phải do AI tự động nghe lén hay suy diễn ngầm qua tin nhắn chat. 

- Ràng buộc bất biến của bảng quy định: **"No personal sensitive inference"** (Tuyệt đối không lưu các chủ đề nhạy cảm như chính trị, tôn giáo, y tế, đời sống riêng tư). 

**2. Ý nghĩa chi tiết của từng thuộc tính (Schema Attributes)**

|**Cột**|**Kiểu dữ liệu**|**Ý nghĩa kỹ thuật & Nghiệp vụ**|
| :- | :- | :- |
|id|uuid PK|<p>Khóa chính định danh duy nhất (sử dụng UUIDv7). </p><p></p>|
|user\_id|uuid FK|<p>Khóa ngoại liên kết với bảng user\_profiles (Quan hệ 1 User : N Topic Interests). </p><p></p>|
|topic\_key|varchar(100)|<p>Khóa chủ đề được chuẩn hóa theo danh mục quản trị (Controlled Taxonomy, ví dụ: tech.golang, gaming.fps, design.uiux). Không cho phép người dùng nhập chuỗi văn bản tự do để đảm bảo tính đồng nhất khi đối soát với bảng community\_topics. </p><p></p>|
|weight|numeric(5,4)|<p>Trọng số thể hiện mức độ yêu thích, giá trị từ 0.0000 đến 1.0000. Chủ đề chọn lúc tạo tài khoản có thể mang trọng số 1.0000, các chủ đề chỉnh sửa phụ có thể giảm dần. </p><p></p>|
|source|interest\_source|<p>Nguồn gốc sở thích, nhận các giá trị Enum: EXPLICIT (người dùng tự tay tích chọn) hoặc IMPORTED (nhập từ các tài khoản liên kết được cho phép). </p><p></p>|
|captured\_at|timestamptz|<p>Thời điểm ghi nhận sở thích này. </p><p></p>|
|expires\_at|timestamptz|<p>Mốc thời gian hết hạn (Stale Signal Expiry). Sở thích của con người thay đổi theo thời gian; một chủ đề quá lâu không được tương tác có thể bị hết hạn để nhường chỗ cho các tín hiệu hành vi mới. </p><p></p>|
|created\_at **/** updated\_at|timestamptz|<p>Thời gian tạo và cập nhật bản ghi theo chuẩn UTC. </p><p></p>|
|version|bigint|<p>Bộ đếm khóa lạc quan (Optimistic Locking) chống ghi đè dữ liệu khi người dùng mở nhiều tab chỉnh sửa profile cùng lúc. </p><p></p>|
**3. Phân tích thiết kế Indexing: Hoạt động bên dưới Database**

Tài liệu định nghĩa 2 chỉ mục ứng viên (Candidate Indexes): 

\


**Index 1:** UNIQUE(user\_id, topic\_key, source)

- **Ý nghĩa toàn vẹn:** Đảm bảo một người dùng không bao giờ bị lưu trùng lặp một chủ đề từ cùng một nguồn. 

- **Tối ưu hóa thao tác Ghi (Upsert):** Khi người dùng cập nhật lại sở thích, hệ thống có thể chạy lệnh chèn an toàn:

\


SQL

INSERT INTO identity.user\_topic\_interests (user\_id, topic\_key, source, weight, updated\_at)

VALUES ($1, $2, 'EXPLICIT', $3, NOW())

ON CONFLICT (user\_id, topic\_key, source) 

DO UPDATE SET weight = EXCLUDED.weight, updated\_at = NOW();

Nhờ chỉ mục UNIQUE này, thao tác cập nhật diễn ra ngay lập tức mà không sinh ra các bản ghi rác. 

**Index 2:** INDEX(user\_id, weight DESC)

- **Ý nghĩa hiệu năng (Access Pattern AP-14 / Candidate Recall):** Khi người dùng mở trang Discovery, Recommendation Service cần lấy ra Top 5 hoặc Top 10 chủ đề mà người này quan tâm nhất: 

\


SQL

SELECT topic\_key, weight 

FROM identity.user\_topic\_interests 

WHERE user\_id = $1 AND (expires\_at IS NULL OR expires\_at > NOW())

ORDER BY weight DESC 

LIMIT 5;

- **Hoạt động của B-tree bên dưới đĩa:**

\


- Cột user\_id đứng đầu theo nguyên tắc tiền tố bên trái (Leftmost Prefix), giúp PostgreSQL nhảy thẳng tới nhánh cây chứa toàn bộ dữ liệu của người dùng đó. 

- Cột weight DESC đã được sắp xếp sẵn từ lớn đến bé ngay tại các trang lá (Leaf Pages) của cây B-Tree. 

- **Tối ưu:** Query Planner chỉ việc duyệt xuôi theo con trỏ B-tree và dừng lại ngay sau khi lấy đủ 5 dòng (LIMIT 5), **triệt tiêu hoàn toàn bước sắp xếp trên bộ nhớ (No In-Memory QuickSort / Zero Disk Temp Spills)**. 

**4. Mối liên kết kiến trúc (Cross-Context Data Flow)**

Dù bảng này thuộc sở hữu vật lý của Schema **Identity & User Profile**, nó là đầu vào quan trọng cho các context khác: 

\


[ User Onboarding / Settings ]

`              `|

`              `v (Ghi dữ liệu Explicit)

[ identity.user\_topic\_interests ]

`              `|

`              `+---> [ discovery.candidate\_generator ] 

`              `|     (Đọc Top Topics -> Tìm các server có tags tương ứng trong community\_topics)[cite: 1, 3]

`              `|

`              `+---> [ analytics.user\_feature\_snapshots ]

`                    `(Gom nhóm thành sparse vector đặc trưng phục vụ huấn luyện mô hình ML)[cite: 1, 3]

Nếu người dùng thay đổi cài đặt quyền riêng tư tại user\_preferences (ví dụ: tắt allow\_discovery hoặc allow\_ai\_features), các pipeline downstream bắt buộc phải bỏ qua dữ liệu từ bảng này theo đúng cam kết về bảo mật. 

Relationships: user\_profiles 1:N

Indexes (candidate DDL): UNIQUE(user\_id,topic\_key,source); INDEX(user\_id,weight DESC)

**1. Tại sao lại chọn (user\_id, topic\_key, source)? (Góc nhìn từ User)**

Trong các ứng dụng mạng xã hội, thương mại điện tử hoặc hệ thống gợi ý, hành động phổ biến nhất là: **"Lấy ra danh sách tất cả các chủ đề mà User A đang quan tâm để hiển thị lên trang cá nhân hoặc feed của họ."**

Lúc này, câu lệnh SQL sẽ là:

sql

SELECT \* FROM user\_topic\_interests WHERE user\_id = $1;

Hãy thận trọng khi sử dụng mã.

- **Nếu Index là (user\_id, topic\_key, source):** Cơ sở dữ liệu (DB) chỉ cần nhảy bộp một phát đến đúng vị trí của user\_id đó, và quét một dải dữ liệu liên tục chứa các topic của user đó. Tốc độ cực kỳ nhanh.
- **Nếu Index là (topic\_key, user\_id, source):** DB sẽ gặp khó khăn. Vì dữ liệu được gom cụm theo từng topic\_key trước, nên các dòng của cùng một user\_id sẽ bị xé lẻ, nằm rải rác ở khắp nơi trong Index. DB buộc phải quét qua toàn bộ bảng (Index Scan) để nhặt nhạnh từng dòng của user đó.
-----
**2. Khi nào nên chọn (topic\_key, user\_id, source)? (Góc nhìn từ Topic)**

Ý kiến của bạn về việc gom cụm theo topic\_key sẽ cực kỳ phát huy tác dụng nếu ứng dụng của bạn chạy các bài toán ngược lại: **"Lấy ra tất cả những người dùng đang quan tâm đến chủ đề Công nghệ (để gửi thông báo, chạy quảng cáo, hoặc phân tích)."**

Lúc này, câu lệnh SQL sẽ là:

sql

SELECT \* FROM user\_topic\_interests WHERE topic\_key = 'cong-nghe';

Hãy thận trọng khi sử dụng mã.

Nếu đây là câu lệnh chạy thường xuyên nhất trong hệ thống của bạn, thì cấu trúc Index (topic\_key, user\_id, source) như bạn nói là **hoàn toàn chính xác và tối ưu hơn**.

-----
**3. Vấn đề "Ít biến động hơn" (Index Fragmentation)**

Bạn có một nhận xét rất hay: topic\_key thường có số lượng hữu hạn (ví dụ: vài trăm danh mục), còn user\_id tăng lên liên tục hàng triệu dòng, nên sắp xếp theo topic\_key cảm giác cấu trúc sẽ ổn định hơn.

Tuy nhiên, trong các hệ quản trị CSDL hiện đại (như PostgreSQL, MySQL sử dụng cấu trúc B-Tree Index):

- Dù bạn xếp cột nào trước, khi có một lượt đăng ký mới hoặc một thao tác chọn topic mới, DB vẫn phải chèn một node mới vào cây Index.
- DB quản lý việc này bằng cơ chế tự động phân tách và cân bằng cây (Page Split). Do đó, sự chênh lệch về hiệu năng ghi (Insert/Update) giữa 2 cách đặt thứ tự index này là **không đáng kể**. Hiệu năng đọc (Select) mới là thứ quyết định.

**💡 Tóm lại quy tắc vàng khi đặt Composite Index (Index nhiều cột):**

Cột nào thường xuyên xuất hiện trong điều kiện WHERE bằng dấu = (Equality) nhiều nhất, hoặc cột nào giúp **thu hẹp phạm vi tìm kiếm nhanh nhất** thì phải đứng **đầu tiên** bên trái.

Do câu lệnh INSERT ... ON CONFLICT (user\_id, topic\_key, source) bắt buộc phải kiểm tra cả 3 cột cùng lúc, nên xét riêng câu lệnh này thì thứ tự nào cũng chạy được. Nhưng để phục vụ cho các câu lệnh SELECT sau đó, người ta chọn user\_id đứng đầu vì nhu cầu *"tìm topic của một user"* thường nhiều gấp bách lần *"tìm danh sách user của một topic"*.

Trong hệ thống của bạn, câu lệnh lấy dữ liệu ra (**SELECT**) đang ưu tiên tìm kiếm theo **user\_id** để hiển thị giao diện, hay tìm theo **topic\_key** để làm báo cáo/gợi ý dữ liệu? Nếu bạn cần tối ưu cả hai, mình có thể gợi ý cách cấu hình phù hợp.

**Trường hợp 1: Index là (user\_id, topic\_key)**

Dữ liệu trong cuốn sổ sẽ được gom cụm sắp xếp theo User trước, rồi trong mỗi User mới sắp xếp theo Topic:

- User 1 - Topic A
- User 1 - Topic B
- User 1 - Topic C
- User 2 - Topic A
- User 2 - Topic C

👉 Khi bạn tìm kiếm: *"User 1 thích những gì?"*, CSDL chỉ cần lật đúng trang của User 1 và **đọc một mạch liên tục (Sequential Scan)** từ dòng đầu đến dòng thứ 3 là lấy đủ các topic A, B, C. Hành động này cực kỳ nhanh vì dữ liệu nằm sát sườn nhau.

-----
**Trường hợp 2: Index là (topic\_key, user\_id)**

Lúc này cuốn sổ lại lật ngược quy tắc, nó gom cụm sắp xếp theo Topic trước, rồi trong mỗi Topic mới xếp theo User:

- Topic A - User 1
- Topic A - User 2
- Topic B - User 1
- Topic C - User 1
- Topic C - User 2

👉 Khi bạn vẫn tìm kiếm câu đó: *"User 1 thích những gì?"*, CSDL sẽ phải làm một việc rất vất vả:

1. Nhảy đến phân đoạn Topic A, lật tìm xem có User 1 không -> Nhặt được 1 dòng.
1. Nhảy sang phân đoạn Topic B, lật tìm xem có User 1 không -> Nhặt được dòng thứ 2.
1. Nhảy tiếp sang phân đoạn Topic C, lật tìm xem có User 1 không -> Nhặt được dòng thứ 3.

Hệ thống phải thực hiện hành động **nhảy cóc (Random Read)** rải rác ở nhiều trang dữ liệu khác nhau trên ổ đĩa. Nếu hệ thống có hàng triệu User và hàng trăm Topic, câu lệnh này sẽ bị **chậm đi rõ rệt** (gặp lỗi Index Scan/Table Scan diện rộng).

-----
**🌟 Kết luận của bạn hoàn toàn chuẩn xác:**

Về mặt ngữ nghĩa và nghiệp vụ (Business Logic), ứng dụng thông thường luôn ưu tiên hiển thị **"Trang cá nhân của một User gồm những chủ đề nào"** trước. Do đó, đặt user\_id đứng đầu là lựa chọn tối ưu nhất cho trải nghiệm người dùng.

Invariants / constraints: No personal sensitive inference

Access patterns: retrieve interests for candidate recall
### **4. user\_blocks**
User-to-user blocks

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**blocker\_user\_id**|uuid FK|Actor|
|**blocked\_user\_id**|uuid|Cross-account identity|
|**reason\_code**|block\_reason|Optional|
|**expires\_at**|timestamptz|Optional expiration|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: user\_profiles 1:N

Quan tâm rằng User này đã block bao nhiêu user thì sẽ đánh UNIQUE tương tự, nếu ngược lại thì câu hỏi phải là User này bị bao nhiêu User khác block

Indexes (candidate DDL): UNIQUE(blocker\_user\_id,blocked\_user\_id); CHECK(blocker\_user\_id<>blocked\_user\_id)

Invariants / constraints: Projection to notification/recommendation

Access patterns: list blocks of actor
### **5. user\_sessions\_audit**
Application session revocation hints, not OIDC token store

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**user\_id**|uuid FK|Owner|
|**session\_hash**|bytea|Hashed token/session id|
|**device\_label**|text|Optional friendly name|
|**started\_at**|timestamptz|Start|
|**last\_active\_at**|timestamptz|Activity|
|**revoked\_at**|timestamptz|Revocation|
|**revocation\_reason**|text|Reason|
|**ip\_prefix**|inet|Truncated IP|
|**user\_agent\_hash**|bytea|Privacy-reduced|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: user\_profiles 1:N

Bảng user\_sessions\_audit thuộc Bounded Context **01 Identity & User Profile**. Nhiệm vụ cốt lõi của bảng này là **theo dõi lịch sử phiên đăng nhập của người dùng và làm đầu mối thu hồi phiên (Session Revocation Hints)**, đồng thời tuân thủ nghiêm ngặt nguyên tắc bảo mật và quyền riêng tư. 

\


**1. Bảng này sinh ra để làm gì? (Security & Architecture Purpose)**

- **Giải quyết điểm yếu kinh điển của Stateless JWT (Token Revocation):**

\


- Trong kiến trúc xác thực OIDC, Access Token (JWT) mang tính chất phi trạng thái (Stateless); server xác thực bằng cách kiểm tra chữ ký số qua JWKS mà không cần truy vấn DB mỗi lần. 

- *Hạn chế:* Nếu người dùng bị mất điện thoại, bị lộ token, hoặc bấm nút *"Đăng xuất khỏi tất cả các thiết bị"*, JWT vẫn có hiệu lực cho đến khi hết hạn tự nhiên. 

- *Giải pháp của GLITCH:* Bảng này lưu vết các phiên đăng nhập hợp lệ và trạng thái bị thu hồi (revoked\_at). Khi một phiên bị thu hồi hoặc người dùng bị cấm, hệ thống dùng dữ liệu này để từ chối làm mới token (Token Refresh) hoặc đóng kết nối WebSocket ngay lập tức. 

- **"Application session revocation hints, not OIDC token store":**

\


- Bảng này **không phải là kho lưu trữ token** thay thế cho OIDC Provider (AWS Cognito User Pools).

- Nhiệm vụ cấp phát, xoay vòng Refresh Token thuộc về IdP. Bảng này chỉ lưu lại "dấu vết" ở tầng ứng dụng để phục vụ kiểm toán và xử lý nghiệp vụ thu hồi phiên nội bộ. 

- **Bảo vệ quyền riêng tư theo thiết kế (Privacy by Design):**

\


- Không lưu trữ trực tiếp địa chỉ IP đầy đủ hay User-Agent thô nhằm tuân thủ các quy định bảo vệ dữ liệu cá nhân (như GDPR). 

**2. Ý nghĩa chi tiết của từng thuộc tính (Schema Attributes)**

|**Cột**|**Kiểu dữ liệu**|**Ý nghĩa kỹ thuật & Nghiệp vụ**|
| :- | :- | :- |
|id|uuid PK|<p>Khóa chính định danh phiên bản ghi (sử dụng UUIDv7). </p><p></p>|
|user\_id|uuid FK|<p>Khóa ngoại liên kết với user\_profiles (1 User có nhiều phiên đăng nhập trên nhiều thiết bị). </p><p></p>|
|session\_hash|bytea|<p>Mã băm (SHA-256) của Session ID hoặc chuỗi định danh phiên từ token. **Bất biến bắt buộc: Tuyệt đối không bao giờ lưu token thô (Never store raw bearer token)** vào database để phòng ngừa rò rỉ dữ liệu khi DB bị dump. </p><p></p>|
|device\_label|text|<p>Tên thiết bị thân thiện do client gửi lên hoặc server chuẩn hóa (ví dụ: *"Chrome trên macOS"*, *"GLITCH iOS App"*) phục vụ hiển thị trên giao diện cài đặt. </p><p></p>|
|started\_at|timestamptz|<p>Thời điểm bắt đầu phiên đăng nhập. </p><p></p>|
|last\_active\_at|timestamptz|<p>Mốc thời gian hoạt động gần nhất (ước lượng định kỳ, không ghi DB sau mỗi click chuột). </p><p></p>|
|revoked\_at|timestamptz|<p>Thời điểm phiên bị hủy bỏ/thu hồi. Nếu giá trị này khác NULL, phiên coi như đã chết. </p><p></p>|
|revocation\_reason|text|<p>Lý do thu hồi: ví dụ USER\_LOGOUT, PASSWORD\_RESET, SUSPICIOUS\_ACTIVITY, ADMIN\_BAN. </p><p></p>|
|ip\_prefix|inet|<p>Địa chỉ IP đã được cắt gọn (Truncated IP / Subnet, ví dụ lưu dạng dải mạng /24 cho IPv4 hoặc /48 cho IPv6). Giữ đủ thông tin để định vị địa lý/quốc gia phục vụ phát hiện bất thường nhưng không lưu IP cá nhân chính xác. </p><p></p>|
|user\_agent\_hash|bytea|<p>Mã băm của chuỗi User-Agent nhằm giảm tính năng nhận dạng dấu vân tay thiết bị (Privacy-reduced device fingerprint). </p><p></p>|
|created\_at **/** updated\_at|timestamptz|<p>Thời gian tạo và sửa bản ghi theo chuẩn UTC. </p><p></p>|
|version|bigint|<p>Khóa lạc quan (Optimistic Locking) phục vụ kiểm soát tranh chấp khi cập nhật trạng thái phiên. </p><p></p>|
**3. Phân tích thiết kế Indexing: Hoạt động bên dưới Database**

Tài liệu định nghĩa 2 chỉ mục cốt lõi: 

\


**Index 1:** UNIQUE(session\_hash)

- **Ý nghĩa nghiệp vụ & Toàn vẹn:** Đảm bảo mỗi phiên đăng nhập chỉ có duy nhất một bản ghi định danh trên hệ thống. 

- **Tại sao dùng kiểu dữ liệu** bytea **thay vì chuỗi** text**?**

\


- Mã băm SHA-256 nhị phân chỉ tốn đúng **32 bytes** lưu trữ dưới dạng bytea. 

- Nếu lưu dưới dạng chuỗi hex varchar(64) hoặc text, dung lượng sẽ tăng lên gấp đôi (64 bytes) cộng thêm overhead của chuỗi.

- Giảm kích thước khóa index từ 64 bytes xuống 32 bytes giúp trang lá B-Tree (Leaf Page 8KB) chứa được nhiều phần tử hơn gấp đôi, giảm số tầng của cây B-Tree và tiết kiệm RAM trong Buffer Pool. 

- **Tối ưu hóa thao tác kiểm tra phiên (Point Lookup -** OlogN**):**

Khi cần kiểm tra phiên có hợp lệ hay đã bị thu hồi:

\


SQL

SELECT revoked\_at, revocation\_reason 

FROM identity.user\_sessions\_audit 

WHERE session\_hash = \x...;

PostgreSQL định vị trực tiếp đến Leaf Page qua cây B-tree với chi phí 2–3 lần đọc trang bộ nhớ. 

**Index 2:** INDEX(user\_id, started\_at DESC)

- **Ý nghĩa truy vấn (Access Pattern: List sessions):** Phục vụ tính năng trên giao diện: *"Xem danh sách các thiết bị đang đăng nhập của tôi"* sắp xếp theo phiên mới nhất lên đầu: 

\


SQL

SELECT id, device\_label, ip\_prefix, started\_at, last\_active\_at, revoked\_at 

FROM identity.user\_sessions\_audit 

WHERE user\_id = $1 

ORDER BY started\_at DESC 

LIMIT 10;

- **Hoạt động của B-Tree bên dưới đĩa:**

\


- **Quy tắc tiền tố bên trái (Leftmost Prefix):** Cột user\_id đứng đầu giúp Query Planner nhảy thẳng đến nhánh cây chỉ chứa dữ liệu của người dùng đó. 

- **Thứ tự sắp xếp sẵn (**started\_at DESC**):** Dữ liệu đã được xếp sẵn theo thời gian giảm dần ngay trên các trang lá. 

- PostgreSQL chỉ việc duyệt xuôi theo con trỏ trang và dừng ngay khi lấy đủ 10 dòng (LIMIT 10), **không tốn CPU để thực hiện thuật toán Sort trong bộ nhớ (Zero In-Memory Sort)**. 

**4. Luồng hoạt động thực tế trong hệ thống GLITCH**

[ Người dùng đăng nhập OIDC qua AWS Cognito User Pools ]

`                    `|

`                    `v (Cấp phát token + sinh Session ID)

[ Tầng Ứng Dụng: Ghi nhận phiên ]

`  `-> Hash Session ID -> INSERT vào identity.user\_sessions\_audit

`                    `|

+-------------------+-------------------+

|                                       |

v (Trường hợp 1: Người dùng bấm Đăng xuất)  v (Trường hợp 2: Quản trị viên Ban tài khoản)

[ UPDATE revoked\_at = NOW() ]          [ UPDATE revoked\_at = NOW() ]

[ revocation\_reason = 'USER\_LOGOUT' ]  [ revocation\_reason = 'ADMIN\_SUSPENSION' ]

`                    `|                                       |

`                    `+-------------------+-------------------+

`                                        `|

`                                        `v (Phát sự kiện qua Outbox)

`                          `[ SessionRevoked Event ]

`                                        `|

`         `+------------------------------+------------------------------+

`         `|                                                             |

`         `v                                                             v

[ glitch-realtime (WebSocket) ]                           [ API Gateway / Auth Guard ]

\- Quét danh sách Socket ID gắn với Session đó             - Từ chối cấp mới Access Token

\- Chủ động ngắt kết nối WSS ngay lập tức[cite: 1, 2]         khi Refresh Token được gửi lên[cite: 2]

Thiết kế này cho phép hệ thống duy trì được ưu điểm tốc độ của JWT ở trạng thái bình thường, nhưng khi xảy ra sự cố bảo mật vẫn có khả năng thu hồi phiên tức thời mà không cần chờ đến khi token tự hết hạn. 

Indexes (candidate DDL): UNIQUE(session\_hash); INDEX(user\_id,started\_at DESC)

Invariants / constraints: Never store raw bearer token

Access patterns: validate revoked session; list sessions

\*\*Chính xác 100%.\*\* Nếu bạn dùng cùng một tài khoản đăng nhập trên điện thoại và trình duyệt laptop, trong bảng `user\_sessions\_audit` sẽ có \*\*2 dòng dữ liệu (2 phiên đăng nhập) hoàn toàn riêng biệt\*\*.

Mối quan hệ giữa `user\_profiles` và `user\_sessions\_audit` là \*\*1 : N (Một người dùng sở hữu Nhiều phiên đăng nhập)\*\*.

\---

\### Dữ liệu thực tế trông sẽ như thế nào?

Giả sử tài khoản của bạn có `user\_id = 9b1deb4d-...`, khi bạn đăng nhập trên cả 2 thiết bị, cơ sở dữ liệu sẽ ghi nhận:

| Cột | Dòng 1 (Trên Điện thoại) | Dòng 2 (Trên Laptop) |

\| --- | --- | --- |

| \*\*`id`\*\* | `01927a3c-...` (UUIDv7 riêng)

` `| `01927a4e-...` (UUIDv7 riêng)

` `|

| \*\*`user\_id`\*\* | `9b1deb4d-...`<br> | `9b1deb4d-...` (Chung ID của bạn)

` `|

| \*\*`session\_hash`\*\* | `\x8f2c...` (Mã băm token điện thoại)

` `| `\xa13d...` (Mã băm token laptop)

` `|

| \*\*`device\_label`\*\* | `"GLITCH iOS App - iPhone 15"`<br> | `"Chrome 130 - macOS"`<br> |

| \*\*`ip\_prefix`\*\* | `14.161.45.0/24` (4G Mobifone)

` `| `118.69.12.0/24` (WiFi FPT)

` `|

| \*\*`started\_at`\*\* | `2026-10-15 08:00:00+00`<br> | `2026-10-15 09:30:00+00`<br> |

| \*\*`revoked\_at`\*\* | `NULL` (Đang hoạt động)

` `| `NULL` (Đang hoạt động)

` `|

\---

\### Tại sao bắt buộc phải tách thành các dòng riêng biệt?

Thiết kế này giải quyết 4 bài toán thực tế của sản phẩm:

1\. \*\*Độc lập phiên làm việc đa thiết bị (Yêu cầu FR-043):\*\*

\* Theo đặc tả FR-043, phiên của thiết bị này \*\*tuyệt đối không được ghi đè hay làm ảnh hưởng phiên của thiết bị khác\*\*. Bạn có thể vừa mở chat trên điện thoại vừa gọi video trên laptop cùng lúc mà không bị đá văng ra ngoài.




2\. \*\*Tính năng giao diện "Quản lý thiết bị đã đăng nhập":\*\*

\* Giống như trên Telegram, Facebook hay Discord, khi vào phần \*Cài đặt bảo mật\*, hệ thống sẽ chạy truy vấn:

\```sql

SELECT device\_label, ip\_prefix, last\_active\_at 

FROM identity.user\_sessions\_audit 

WHERE user\_id = $1 AND revoked\_at IS NULL 

ORDER BY started\_at DESC;

\```


\* Bạn sẽ nhìn thấy danh sách tất cả các máy đang đăng nhập tài khoản của mình.




3\. \*\*Đăng xuất từ xa có chọn lọc (Selective Remote Logout):\*\*

\* Nếu bạn để quên máy tính ở trường học hoặc quán net, bạn chỉ cần cầm điện thoại lên và bấm \*"Đăng xuất khỏi Chrome macOS"\*.


\* Server chỉ cập nhật đúng dòng của máy tính:

\```sql

UPDATE identity.user\_sessions\_audit 

SET revoked\_at = NOW(), revocation\_reason = 'USER\_REMOTE\_LOGOUT' 

WHERE id = :laptop\_session\_id;

\```


\* Phiên trên máy tính sẽ lập tức bị thu hồi và ngắt kết nối WebSocket, trong khi điện thoại của bạn \*\*vẫn giữ nguyên đăng nhập và dùng bình thường\*\*.




4\. \*\*Phát hiện truy cập bất thường:\*\*

\* Vì mỗi dòng lưu riêng `ip\_prefix` và `user\_agent\_hash`, nếu tài khoản của bạn đang dùng tại Việt Nam mà đột nhiên có một dòng session mới xuất hiện từ dải IP lạ ở nước ngoài, hệ thống an toàn sẽ phát hiện được ngay để gửi thông báo cảnh báo bảo mật.
### **6. account\_deletion\_requests**
Deletion execution/control

Bảng account\_deletion\_requests thuộc Bounded Context **01 Identity & User Profile**. Đây là bảng đóng vai trò **cỗ máy điều phối và kiểm soát quy trình xóa tài khoản (Deletion Execution & Control)** của người dùng trên toàn bộ hệ thống GLITCH. 

Bảng này được thiết kế để giải quyết bài toán tuân thủ pháp lý về quyền riêng tư (tiêu chuẩn **"Right to be Forgotten" - Quyền được lãng quên** theo GDPR / luật dữ liệu), đồng thời đảm bảo an toàn cho kiến trúc microservices phân tán. 

\


**1. Tại sao không xóa thẳng tay (**DELETE FROM user\_profiles**) mà phải có bảng này?**

Nếu một hệ thống cho người dùng bấm "Xóa tài khoản" rồi chạy ngay lệnh DELETE vật lý trên cơ sở dữ liệu, hệ thống sẽ gặp các thảm họa kỹ thuật và pháp lý: 

\


1. **Dữ liệu phân tán ở khắp nơi (Distributed Data Sprawl):** Một người dùng không chỉ có một dòng trong bảng user\_profiles. Họ còn có hàng ngàn tin nhắn chat, ảnh/video trên S3, chỉ mục tìm kiếm trên Elasticsearch, vector embeddings trên cơ sở dữ liệu vector, các vector đặc trưng ML, và hàng loạt cache trên Redis. Không một API đơn lẻ nào có thể xóa sạch tất cả những thứ đó trong vài mili-giây. 

1. **Thời gian ân hạn để đổi ý (Cooling-off / Grace Period):** Tương tự như Facebook hay Google, khi bấm xóa tài khoản, hệ thống thường lên lịch sau 14 hoặc 30 ngày mới thực sự xóa hẳn dữ liệu để người dùng có cơ hội hủy yêu cầu nếu lỡ tay hoặc bị hacker phá hoại. 

1. **Chặn xóa vì lý do pháp lý (**Legal Hold**):** Nếu một tài khoản đang bị điều tra về tội phạm mạng, lừa đảo, hoặc vi phạm chính sách đang có tranh chấp khiếu nại, người dùng **không được phép xóa tài khoản để tiêu hủy bằng chứng**. Bảng này có cơ chế chặn đứng quy trình xóa nếu có lệnh pháp lý. 

1. **Không làm vỡ cấu trúc hội thoại của người khác:** Trong phòng chat có 10 người, nếu xóa cứng tài khoản của 1 người kéo theo xóa hết tin nhắn của họ, các câu trả lời (replies), threads của 9 người còn lại sẽ bị đứt gãy ngữ cảnh. Do đó, hệ thống cần một quy trình xử lý chuyển đổi: ẩn danh hóa (anonymize) hoặc đánh dấu tombstone thay vì xóa vụn dữ liệu. 

**2. Ý nghĩa chi tiết từng thuộc tính (Schema Attributes)**

|**Cột**|**Kiểu dữ liệu**|**Ý nghĩa kỹ thuật & Nghiệp vụ**|
| :- | :- | :- |
|id|uuid PK|<p>Khóa chính định danh duy nhất của yêu cầu xóa (UUIDv7). </p><p></p>|
|user\_id|uuid FK|<p>Khóa ngoại liên kết với user\_profiles (ai là người yêu cầu xóa). </p><p></p>|
|requested\_at|timestamptz|<p>Thời điểm người dùng gửi yêu cầu xóa qua API. </p><p></p>|
|scheduled\_for|timestamptz|<p>Mốc thời gian được lên lịch để thực thi xóa vĩnh viễn (ví dụ: requested\_at + 30 days). </p><p></p>|
|state|deletion\_state|<p>Trạng thái của quy trình xóa (xem chi tiết máy trạng thái bên dưới). </p><p></p>|
|legal\_hold|boolean|<p>Cờ đóng băng pháp lý. Nếu là true, quy trình xóa bị tạm dừng vô thời hạn cho đến khi bộ phận pháp lý/compliance gỡ cờ. </p><p></p>|
|processed\_at|timestamptz|<p>Thời điểm hoàn tất toàn bộ quá trình xóa lan truyền sang các hệ thống con. </p><p></p>|
|failure\_code|text|<p>Mã lỗi nếu quá trình xóa bị sự cố giữa chừng (ví dụ: S3\_TIMEOUT, ELASTICSEARCH\_UNREACHABLE) để worker biết đường retry. </p><p></p>|
|idempotency\_key|uuid|<p>Khóa chống trùng lặp. Ngăn việc người dùng bấm nút xóa liên tục tạo ra nhiều bản ghi tác vụ trùng nhau. </p><p></p>|
|created\_at **/** updated\_at|timestamptz|<p>Thời gian tạo và cập nhật bản ghi UTC. </p><p></p>|
|version|bigint|<p>Khóa lạc quan (Optimistic Locking) chống xung đột khi worker và người dùng cùng can thiệp vào một yêu cầu. </p><p></p>|
**3. Cỗ máy trạng thái (**deletion\_state**)**

Trạng thái của bản ghi di chuyển tuần tự qua một State Machine nghiêm ngặt: 

\


[ Người dùng bấm Xóa ]

`          `|

`          `v

`     `REQUESTED (Đã tiếp nhận yêu cầu)

`          `|

`          `v

`     `SCHEDULED (Đang trong thời gian chờ ân hạn 30 ngày)

`          `|

`          `+----------------------------+

`          `| (Hết hạn 30 ngày)          | (Phát hiện đang bị điều tra vi phạm)

`          `v                            v

`     `PROCESSING <============== PAUSED\_LEGAL\_HOLD

`          `|                    (Tạm dừng, đóng băng chứng cứ)

`     `+----+----+

`     `|         |

`     `v         v

` `COMPLETED   FAILED (Gặp lỗi hệ thống -> Lưu failure\_code để chạy lại)

\


- REQUESTED **/** SCHEDULED**:** Tài khoản bị khóa đăng nhập ngay lập tức (user\_profiles.status = 'DELETION\_PENDING'). Người dùng không thể gửi tin nhắn mới hay thay đổi dữ liệu. 

- PAUSED\_LEGAL\_HOLD**:** Nếu tài khoản bị cờ legal\_hold = true, trạng thái này ngăn chặn không cho worker đụng vào dữ liệu cho đến khi có phê duyệt từ admin. 

- PROCESSING**:** Worker bắt đầu kích hoạt quy trình xóa dữ liệu lan truyền. 

- COMPLETED**:** Toàn bộ dữ liệu định danh đã được xóa hoặc ẩn danh thành công. 

**4. Thiết kế Indexing bên dưới Database**

Tài liệu định nghĩa 2 chỉ mục cốt lõi phục vụ chính xác 2 mục đích: 

\


**Index 1:** UNIQUE(user\_id, idempotency\_key)

- **Ý nghĩa:** Đảm bảo tính toàn vẹn (Integrity). 

- **Tác dụng:** Một người dùng tại một thời điểm thao tác chỉ có thể kích hoạt đúng một tác vụ xóa hợp lệ. Nếu mạng lag và app gửi 5 request xóa cùng lúc, DB chỉ cho phép đúng 1 dòng được chèn vào, 4 request còn lại nhận phản hồi idempotent an toàn. 

**Index 2:** INDEX(state, scheduled\_for)

- **Ý nghĩa:** Tối ưu hóa truy vấn cho tiến trình quét nền tự động (Access Pattern: *"Select due deletion jobs"*). 

- **Hoạt động bên dưới đĩa & B-Tree:** Mỗi đêm hoặc mỗi giờ, một cronjob worker sẽ chạy câu truy vấn để tìm các tài khoản đã hết hạn ân hạn và sẵn sàng để xóa: 

\


SQL

SELECT id, user\_id 

FROM identity.account\_deletion\_requests 

WHERE state = 'SCHEDULED' AND scheduled\_for <= NOW() 

LIMIT 100;

- Cột state đứng đầu theo nguyên tắc tiền tố bên trái (Leftmost Prefix), giúp PostgreSQL nhảy thẳng tới phân vùng nhánh cây chỉ chứa các bản ghi đang ở trạng thái SCHEDULED (bỏ qua hàng ngàn bản ghi đã COMPLETED). 

- Cột scheduled\_for đứng sau giúp DB thực hiện quét khoảng (Range Scan) lấy ra các bản ghi có thời gian nhỏ hơn hoặc bằng NOW(). 

- **Hiệu năng:** Truy vấn chỉ mất chưa đầy 1 mili-giây, không quét toàn bảng (Seq Scan) và không gây tải cho Database. 

**5. Hành trình Xóa lan truyền thực tế (User Journey J09 - Delete Propagation)**

Khi bản ghi chuyển sang PROCESSING, sự kiện UserAccountDeletionStarted được ghi vào bảng outbox\_events và phát tán đi khắp các Bounded Contexts khác để thực hiện xóa dọn dẹp (Cascade Purge): 

\


[ account\_deletion\_requests: PROCESSING ]

`                   `|

`                   `v (Phát sự kiện qua Outbox / SQS)

`        `[ UserAccountDeletionStarted ]

`                   `|

`   `+---------------+---------------+---------------+---------------+

`   `|                               |                               |

`   `v                               v                               v

[ 06. Search & Knowledge ]  [ 07. Recommendation ]       [ 03. Messaging & Assets ]

\- Xóa docs khỏi             - Purge dữ liệu hành vi      - Xóa avatars, assets trên S3/MinIO[cite: 1, 3].

`  `Elasticsearch[cite: 1, 3].  tương tác.     - Tin nhắn: Giữ lại ID + Seq để không

\- Xóa embeddings khỏi       - Xóa vector feature         vỡ channel, nhưng nội dung được ẩn danh

`  `Vector store[cite: 1, 3].   cá nhân hóa.   hoặc gán tombstone ("Deleted User")[cite: 2, 3].

\- Hủy các cached RAG[cite: 1, 2].

Sau khi tất cả các dịch vụ downstream hoàn tất việc thanh trừng dữ liệu và gửi xác nhận thành công, bản ghi trong account\_deletion\_requests được cập nhật thành COMPLETED cùng mốc thời gian processed\_at = NOW()[cite: 2, 3]. Toàn bộ quy trình này diễn ra tự động, có thể phục hồi nếu worker gặp lỗi, và có đầy đủ bằng chứng kiểm toán để xuất trình khi có yêu cầu thanh tra pháp lý[cite: 2, 3].

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**user\_id**|uuid FK|Owner|
|**requested\_at**|timestamptz|Request|
|**scheduled\_for**|timestamptz|Erasure schedule|
|**state**|deletion\_state|State machine|
|**legal\_hold**|boolean|Retention block|
|**processed\_at**|timestamptz|Done|
|**failure\_code**|text|Retry diagnosis|
|**idempotency\_key**|uuid|Operation id|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: user\_profiles 1:N

Indexes (candidate DDL): UNIQUE(user\_id,idempotency\_key); INDEX(state,scheduled\_for)

Invariants / constraints: Deletion propagates via outbox

Access patterns: select due deletion jobs
## **02 Community & Access**
12 entities. Field format: attribute / PostgreSQL type / ý nghĩa. Nullable phải được quyết định bởi state machine; các optional được diễn giải trong column description, không coi tất cả NOT NULL.
### **1. communities**
Tenant/root aggregate

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**owner\_user\_id**|uuid|Logical reference identity|
|**slug**|varchar(80)|Public slug|
|**slug\_normalized**|varchar(80)|Unique normalized|
|**name**|varchar(140)|Display|
|**description**|text|Sanitized|
|**icon\_object\_key**|text|Asset|
|**banner\_object\_key**|text|Asset|
|**visibility**|community\_visibility|Public/Private/Unlisted|
|**join\_policy**|join\_policy|Open/Approval/Invite|
|**member\_limit**|integer|Entitlement snapshot|
|**max\_members\_reserved**|integer|Reserved invitations if policy|
|**member\_count**|integer|Authoritative guarded counter|
|**state**|community\_state|Active/Archived/Deleted|
|**rules\_version**|integer|Rules revision|
|**policy\_version**|bigint|ACL change watermark|
|**settings**|jsonb|Limited stable settings|
|**archived\_at**|timestamptz|Archive|
|**deleted\_at**|timestamptz|Tombstone|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: categories/channels/memberships/roles 1:N

Indexes (candidate DDL): UNIQUE(slug\_normalized) WHERE deleted\_at IS NULL; INDEX(visibility,state,created\_at DESC)

Invariants / constraints: member\_count CHECK>=0, <=member\_limit; owner transfer guarded

Access patterns: public discovery; owner communities
### **2. community\_memberships**
Member aggregate, join/ban lifecycle

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**community\_id**|uuid FK|Tenant|
|**user\_id**|uuid|Identity logical ref|
|**status**|membership\_status|Invited/Pending/Active/Left/Kicked/Banned|
|**joined\_at**|timestamptz|Join time|
|**left\_at**|timestamptz|Leave time|
|**banned\_until**|timestamptz|Timeout|
|**ban\_reason**|text|Restricted|
|**invited\_by\_user\_id**|uuid|Actor|
|**nickname**|varchar(100)|Community name|
|**roles\_version**|bigint|Version for permission cache|
|**last\_read\_at**|timestamptz|Optional summary|
|**last\_active\_at**|timestamptz|Activity|
|**muted\_until**|timestamptz|Mute|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: communities 1:N

Indexes (candidate DDL): UNIQUE(community\_id,user\_id); INDEX(user\_id,status,joined\_at DESC); INDEX(community\_id,status)

Invariants / constraints: State transitions and ban gate

Access patterns: lookup active membership by (community,user); my communities

Trong Bounded Context **02 Community & Access**, hai bảng **communities** và **community\_memberships** đóng vai trò là xương sống quản trị tổ chức: một bảng đại diện cho **Không gian Cộng đồng (Tenant/Server Aggregate Root)**, và một bảng đại diện cho **Mối quan hệ và Vòng đời của từng thành viên trong không gian đó (Member Aggregate)**.

**PHẦN 1: BẢNG communities (Tổ chức / Máy chủ / Server)**

+-----------------------------------------------------------------------------------+

|                            BẢNG community.communities                             |

+-----------------------------------------------------------------------------------+

|  id (PK)                  | UUIDv7 định danh duy nhất của Community               |

|  owner\_user\_id            | Tham chiếu logic tới user\_profiles (Không có DB FK)   |

|  slug / slug\_normalized   | Đường dẫn định danh URL công khai (unique khi active) |

|  name / description       | Tên hiển thị và mô tả cộng đồng                       |

|  visibility               | PUBLIC / PRIVATE / UNLISTED                           |

|  join\_policy              | OPEN / APPROVAL / INVITE\_ONLY                         |

|  member\_count             | Bộ đếm số thành viên thực tế (CHECK ràng buộc)        |

|  member\_limit             | Hạn mức thành viên tối đa theo gói cước (Entitlement) |

|  policy\_version           | Watermark phiên bản quyền để xóa cache toàn server    |

|  state                    | ACTIVE / ARCHIVED / DELETING / DELETED                |

|  version                  | Khóa lạc quan (Optimistic Locking)                    |

+-----------------------------------------------------------------------------------+

**1. Bản chất kiến trúc**

- **Tenant Root Aggregate:** Trong mô hình đa người thuê (Multi-tenancy) mức logic của GLITCH, mỗi cộng đồng là một "Tenant". Mọi tài nguyên khác như danh mục (categories), kênh chat (channels), vai trò (roles), lời mời (invites) đều phải trực thuộc một community\_id.
- **Không tạo Foreign Key vật lý với User:** Cột owner\_user\_id chỉ lưu chuỗi UUID tham chiếu logic sang schema identity.user\_profiles. Điều này đảm bảo ranh giới Bounded Context không bị phụ thuộc chéo mức cơ sở dữ liệu (Loose Coupling).

**2. Các thuộc tính kỹ thuật then chốt**

- **slug\_normalized:** Đường dẫn tĩnh thân thiện (ví dụ: golang-vietnam). Được chuẩn hóa (viết thường, loại bỏ ký tự lạ) để ngăn ngừa xung đột URL và mạo danh.
- **member\_count & member\_limit:**
  - member\_limit được snapshot từ gói cước của chủ sở hữu (Context 04 Subscription).
  - member\_count là bộ đếm có thẩm quyền được bảo vệ bằng ràng buộc cứng:

SQL

CHECK (member\_count >= 0 AND member\_count <= member\_limit)

Bảo đảm không bao giờ có lỗi logic khiến số thành viên vượt quá gói cước đã mua hoặc bị âm.

- **policy\_version (bigint) - Trụ cột quản lý Cache quyền:**
  - Khi Admin của cộng đồng thay đổi phân quyền lớn (ví dụ: đổi quyền của nhóm @everyone), việc đi xóa từng key cache của 50.000 thành viên trong Redis là bất khả thi (gây nghẽn Redis).
  - *Giải pháp:* Server chỉ cần tăng policy\_version = policy\_version + 1 trên bảng này. Các key cache quyền đều được gắn kèm version này (ví dụ: acl:{community\_id}:{user\_id}:v{policy\_version}). Khi version tăng lên, toàn bộ cache cũ lập tức bị vô hiệu hóa mà không cần tốn công xóa.

**3. Thiết kế Index bên dưới Database**

- **UNIQUE(slug\_normalized) WHERE deleted\_at IS NULL (Partial Unique Index):**
  - Tương tự như handle\_normalized của User, chỉ kiểm tra trùng slug đối với các server đang hoạt động.
  - Nếu một server cũ bị giải tán (deleted\_at IS NOT NULL), slug đó được giải phóng để cộng đồng khác có thể lấy lại.
- **INDEX(visibility, state, created\_at DESC):**
  - Candidate cho trang Khám phá (liên quan ARCH-AP-16; không phải DB-AP-01 là OIDC subject):

SQL

SELECT id, name, slug, member\_count FROM community.communities 

WHERE visibility = 'PUBLIC' AND state = 'ACTIVE' 

ORDER BY created\_at DESC LIMIT 30;

- Cột equality (visibility, state) đứng trước, cột sắp xếp (created\_at DESC) đứng sau giúp PostgreSQL định vị nhánh cây B-tree và đọc dữ liệu thẳng từ trang lá mà **không phải sắp xếp trong RAM**.

**PHẦN 2: BẢNG community\_memberships (Thành viên trong Cộng đồng)**

+-----------------------------------------------------------------------------------+

|                      BẢNG community.community\_memberships                         |

+-----------------------------------------------------------------------------------+

|  id (PK)                  | UUIDv7 định danh bản ghi thành viên                   |

|  community\_id (FK)        | Trực thuộc Community nào                              |

|  user\_id                  | Tham chiếu logic tới user\_profiles                    |

|  status                   | INVITED / PENDING / ACTIVE / LEFT / KICKED / BANNED   |

|  nickname                 | Biệt danh riêng trong cộng đồng này                   |

|  roles\_version            | Phiên bản vai trò của riêng cá nhân thành viên này    |

|  banned\_until / ban\_reason| Thời hạn và lý do cấm (nếu bị kỷ luật)                |

|  muted\_until              | Thời hạn bị tắt quyền chat (Timeout)                  |

|  joined\_at / left\_at      | Dấu mốc gia nhập và rời đi                            |

|  version                  | Khóa lạc quan (Optimistic Locking)                    |

+-----------------------------------------------------------------------------------+

**1. Bản chất kiến trúc**

- **Aggregate quản lý Vòng đời Thành viên:** Đây là bảng trung gian biến mối quan hệ nhiều-nhiều (N:M) giữa User và Community thành các thực thể có trạng thái rõ ràng.
- Một người dùng tham gia vào 5 cộng đồng khác nhau sẽ có **5 dòng dữ liệu độc lập** trong bảng này.

**2. Các thuộc tính kỹ thuật then chốt**

- **roles\_version (bigint):**
  - Mỗi khi thành viên này được gắn thêm Role mới hoặc bị tước Role cũ (qua bảng membership\_role\_grants), roles\_version của riêng người này sẽ tăng lên (+1).
  - Kết hợp với policy\_version của Community, hệ thống tạo thành cơ chế vô hiệu hóa cache quyền 2 tầng siêu tốc: cấp toàn server và cấp từng cá nhân.
- **banned\_until & ban\_reason:**
  - Hệ thống hỗ trợ cấm có thời hạn (Timeout / Temporary Ban).
  - Khi kiểm tra quyền, nếu status = 'BANNED' và banned\_until > NOW(), mọi thao tác gửi tin, đọc kênh đều bị chặn đứng ngay tại cửa kiểm soát (Fail-closed).

**3. Cỗ máy trạng thái thành viên (membership\_status)**

Vòng đời của thành viên vận hành theo quy tắc nghiêm ngặt:

`   `(Được mời)          (Bấm tham gia)

`   `INVITED ------------> ACTIVE <------------ PENDING (Chờ duyệt)

`                            `|

`            `+---------------+---------------+

`            `|               |               |

`            `v (Tự rời đi)   v (Bị đuổi)     v (Bị cấm)

`          `LEFT            KICKED          BANNED

`            `|               |               |

`            `+---------------+               | (Được gỡ Ban)

`                    `|                       v

`                    `+-----------------> ACTIVE (Tham gia lại)

**4. Thiết kế Index bên dưới Database**

Bảng này sở hữu 3 chỉ mục được tối ưu hóa cho các Access Pattern khắt khe nhất:

- **UNIQUE(community\_id, user\_id):**
  - **Tính bất biến:** Một người dùng không bao giờ có thể tồn tại 2 bản ghi thành viên trong cùng một cộng đồng.
  - Khi người dùng bị Kick rồi tham gia lại, hệ thống chỉ cập nhật dòng cũ (UPDATE status = 'ACTIVE') thay vì chèn dòng mới, tránh phình to dữ liệu rác.
- **INDEX(user\_id, status, joined\_at DESC) (Tối ưu truy vấn AP-02):**
  - Phục vụ cho màn hình hiển thị danh sách Server bên thanh bên trái của giao diện người dùng:

SQL

SELECT community\_id FROM community.community\_memberships 

WHERE user\_id = $1 AND status = 'ACTIVE' 

ORDER BY joined\_at DESC;

- Nhờ B-Tree sắp xếp theo (user\_id, status), PostgreSQL trỏ thẳng tới nhánh cây của người dùng đó, lọc ngay các server đang ACTIVE và lấy danh sách ra trong vài phần mười mili-giây.
- **INDEX(community\_id, status):**
  - Phục vụ cho tính năng hiển thị danh sách thành viên trong server (Member List) hoặc đếm số lượng người bị cấm / đang chờ duyệt của kiểm duyệt viên.

**PHẦN 3: SỰ PHỐI HỢP GIỮA HAI BẢNG TRONG KỊCH BẢN THỰC CHIẾN**

**Kịch bản: Người dùng bấm tham gia Cộng đồng qua Link mời (User Journey J01)**

Khi người dùng bấm vào một đường link mời, hai bảng này phối hợp trong một **Database Transaction nguyên tử** như sau:

[ Bắt đầu Transaction ]

`  `1. Kiểm tra bảng community\_invites: Link mời còn hạn và còn slot không?

`  `2. Khóa dòng cộng đồng:

`     `SELECT member\_limit, member\_count FROM community.communities 

`     `WHERE id = :cid FOR UPDATE;



`  `3. Kiểm tra: Nếu member\_count >= member\_limit -> HỦY (Server đã đầy hạn mức)[cite: 2, 3]!



`  `4. Ghi nhận thành viên vào community\_memberships:

`     `INSERT INTO community.community\_memberships (community\_id, user\_id, status, joined\_at)

`     `VALUES (:cid, :uid, 'ACTIVE', NOW())

`     `ON CONFLICT (community\_id, user\_id) 

`     `DO UPDATE SET status = 'ACTIVE', left\_at = NULL WHERE community\_memberships.status <> 'BANNED';

`     `(Nếu đang bị BANNED thì không cho tham gia lại)[cite: 2, 3].

`  `5. Tăng bộ đếm thành viên ở bảng communities:

`     `UPDATE community.communities 

`     `SET member\_count = member\_count + 1 

`     `WHERE id = :cid;

`  `6. Ghi sự kiện MemberJoined vào outbox\_events để báo cho WebSocket Realtime[cite: 1, 2, 3].

[ COMMIT Transaction ]

Nhờ thiết kế này, kể cả khi có 100 người cùng ấn tham gia một server chỉ còn đúng 1 suất cuối cùng, ràng buộc CHECK (member\_count <= member\_limit) và cơ chế khóa dòng đảm bảo chỉ có duy nhất 1 người vào thành công, 99 người còn lại nhận thông báo lỗi server đã đầy một cách an toàn và chính xác tuyệt đối[cite: 2, 3].

### **3. community\_roles**
Named permission bundles

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**community\_id**|uuid FK|Tenant|
|**name**|varchar(80)|Role|
|**priority**|integer|Role hierarchy|
|**allow\_bits**|bit(128)|Allowed actions|
|**deny\_bits**|bit(128)|Denied actions|
|**is\_default**|boolean|Default member role|
|**is\_managed**|boolean|Cannot mutate system role|
|**color\_hex**|char(7)|UI|
|**position**|integer|Display ordering|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: communities 1:N

Indexes (candidate DDL): UNIQUE(community\_id,name); INDEX(community\_id,priority DESC)

Invariants / constraints: deny overrides allow per documented evaluator

Access patterns: resolve role grants

**1. Các điểm kỹ thuật then chốt bên dưới Database:**

- **Tính toán siêu tốc bằng Bitwise (bit(128)):**
  - Thay vì tạo một bảng phụ chứa hàng trăm dòng quyền (như can\_chat, can\_kick, can\_stream), GLITCH ánh xạ mỗi quyền hạn thành một vị trí bit trong chuỗi bit(128). 
  - Ví dụ:
    - Bit 0: Quyền gửi tin nhắn (SEND\_MESSAGES)
    - Bit 1: Quyền đính kèm file (ATTACH\_FILES)
    - Bit 2: Quyền kick thành viên (KICK\_MEMBERS)
  - Khi server kiểm tra quyền của người dùng, CPU chỉ mất **vài nano-giây** để thực hiện phép toán logic nhị phân (AND, OR, NOT) trên chuỗi bit này, không cần chạy các câu lệnh JOIN phức tạp. 
- **Cột priority (Phân cấp quyền lực - Hierarchy):**
  - Ngăn chặn lỗ hổng leo thang đặc quyền (Privilege Escalation): Người có Role ở vị trí priority = 50 không thể chỉnh sửa, gán quyền hoặc kick một người mang Role có priority = 100. 
- **is\_default & is\_managed:**
  - is\_default = true: Thường là vai trò @everyone (hoặc @Member), tự động gán cho bất kỳ ai vừa tham gia. 
  - is\_managed = true: Các role do hệ thống sinh ra (như role gắn với bot/tích hợp), người dùng không thể tự tiện đổi hay xóa nhầm. 

**2. Thiết kế Indexing bên dưới:**

- **UNIQUE(community\_id, name):** Đảm bảo trong cùng một Community không thể có hai Role trùng tên nhau. 
- **INDEX(community\_id, priority DESC):** Tối ưu hóa việc tải danh sách vai trò theo thứ tự quyền lực từ cao xuống thấp để hiển thị danh sách thành viên hoặc tính toán quyền ưu tiên. 

### **4. membership\_role\_grants**
Many-to-many memberships and roles

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**community\_id**|uuid|Tenant redundancy for boundaries|
|**membership\_id**|uuid FK|Member|
|**role\_id**|uuid FK|Role|
|**granted\_by\_user\_id**|uuid|Actor|
|**granted\_at**|timestamptz|Grant time|
|**expires\_at**|timestamptz|Temporary grant|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: memberships N:M roles

Indexes (candidate DDL): UNIQUE(membership\_id,role\_id); INDEX(role\_id,membership\_id)

Invariants / constraints: Enforce role/community match inside same transaction

Access patterns: get roles for member

**1. Các điểm kỹ thuật then chốt:**

- **Hỗ trợ Vai trò Tạm thời (expires\_at):**
  - Hỗ trợ các use-case thực tế: Mua vai trò VIP trong 30 ngày, hoặc bị phạt giáng chức tạm thời trong 7 ngày. 
  - Khi kiểm tra quyền, nếu expires\_at IS NOT NULL AND expires\_at <= NOW(), vai trò đó sẽ bị coi là hết hạn và lập tức bị loại bỏ khỏi luồng tính quyền. 
- **community\_id lưu dư thừa có chủ ý (Denormalization):**
  - Về mặt lý thuyết chuẩn hóa, chỉ cần membership\_id và role\_id là đủ. 
  - *Tại sao lại lưu thêm community\_id?* Để đảm bảo **Toàn vẹn ranh giới Tenant (Boundary Matching Constraint)**: Đảm bảo thành viên thuộc Server A **chỉ có thể được gán các Role cũng thuộc Server A**, ngăn chặn triệt để lỗi cấp nhầm Role của Server khác. 
- **Lưu vết người cấp (granted\_by\_user\_id):**
  - Phục vụ cho kiểm toán bảo mật (Audit Log). Nếu một tài khoản bị gán nhầm quyền Admin hoặc có hành vi phá hoại, hệ thống luôn truy vết được quản trị viên nào đã bấm gán quyền đó. 

**2. Thiết kế Indexing bên dưới:**

- **UNIQUE(membership\_id, role\_id):**
  - Ngăn chặn việc một thành viên bị gán trùng một vai trò 2 lần. 
  - Nếu admin bấm gán nhầm nhiều lần, Database sẽ chạm ràng buộc Unique này và chặn lại ngay lập tức. 
- **INDEX(role\_id, membership\_id):**
  - Đảo ngược thứ tự tra cứu (Reverse Index). 
  - Phục vụ câu hỏi ngược lại: *"Hiện tại có những ai đang giữ vai trò @Moderator?"* (thường dùng khi thông báo mention @Moderator hoặc kiểm duyệt nội bộ). 

### **5. channel\_categories**
Channel grouping/order

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**community\_id**|uuid FK|Tenant|
|**name**|varchar(120)|Name|
|**position**|numeric(18,6)|Fractional position|
|**state**|resource\_state|Active/Archived|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: communities 1:N

Indexes (candidate DDL): INDEX(community\_id,position,id)

Invariants / constraints: Position optimistic update

Access patterns: list category hierarchy

**1. Bảng channel\_categories (Danh mục nhóm kênh)**

- **Vai trò:** Gom nhóm các kênh có cùng chủ đề lại với nhau (ví dụ: *Khu vực Chung*, *Đồ án*, *Giải trí*) và quản lý thứ tự hiển thị của chúng. 
- **Kỹ thuật Fractional Indexing với position numeric(18,6):**
  - Thay vì đánh số thứ tự bằng số nguyên (1, 2, 3...), hệ thống dùng số thực có độ chính xác cố định numeric(18,6). 
  - *Tại sao không dùng số nguyên?* Nếu một server có 100 kênh, khi Admin kéo thả kênh thứ 100 lên vị trí số 2, nếu dùng số nguyên bạn sẽ phải chạy lệnh UPDATE dịch chuyển vị trí cho 99 dòng còn lại, gây tốn I/O và khóa bảng. 
  - *Cách hoạt động của numeric(18,6):* Khi chèn một mục mới vào giữa vị trí 1.000000 và 2.000000, hệ thống chỉ cần lấy trung bình cộng: 1+2/2=1.500000 và cập nhật **đúng 1 dòng duy nhất**. Kết hợp với cột version (Optimistic Locking), nếu hai Admin cùng kéo thả kênh một lúc, một người sẽ thành công và người kia nhận mã lỗi 409 Conflict (FR-012, kịch bản lỗi F-016). 
- **Thiết kế Index:** INDEX(community\_id, position, id) giúp PostgreSQL lấy toàn bộ danh mục của một community theo đúng thứ tự sắp xếp từ trên xuống dưới chỉ bằng một lần quét nhánh B-Tree mà không cần SORT trong RAM. 

### **6. channels**
Authorization resource for text, live or voice

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**community\_id**|uuid FK|Tenant|
|**category\_id**|uuid FK|Optional category|
|**name**|varchar(100)|Name|
|**slug**|varchar(100)|Unique in community|
|**channel\_type**|channel\_type|Text/Announcement/Live|
|**visibility**|channel\_visibility|Inherited/Public/Private|
|**topic**|text|Description|
|**position**|numeric(18,6)|Ordering|
|**slowmode\_seconds**|integer|Write limit|
|**nsfw**|boolean|Safety labeling|
|**retention\_days**|integer|Override|
|**message\_count**|bigint|Approximate projection|
|**last\_message\_id**|uuid|Logical messaging ref|
|**permission\_version**|bigint|Cache fencing watermark|
|**state**|resource\_state|Active/Archived|
|**archived\_at**|timestamptz|Archive|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: communities 1:N; categories 1:N

Indexes (candidate DDL): UNIQUE(community\_id,slug); INDEX(community\_id,category\_id,position,id)

Invariants / constraints: FK community ID with category belongs same community

Access patterns: list channel tree; evaluate ACL

**2. Bảng channels (Kênh giao tiếp & Tài nguyên phân quyền)**

- **Vai trò:** Là đơn vị tài nguyên cốt lõi để kiểm soát quyền truy cập cho chat văn bản (TEXT), kênh thông báo một chiều (ANNOUNCEMENT), hoặc phòng phát trực tiếp OME (LIVE). 
- **Các thuộc tính kỹ thuật đặc biệt:**
  - **category\_id (Optional FK):** Có thể NULL vì một kênh có thể nằm độc lập bên ngoài mà không thuộc bất kỳ danh mục nào. Ràng buộc toàn vẹn bắt buộc category\_id phải thuộc cùng một community\_id với kênh đó. 
  - **visibility (INHERIT, PUBLIC, PRIVATE):** Nếu đặt là INHERIT, kênh sẽ kế thừa nguyên trạng quyền hiển thị từ danh mục hoặc server cha; nếu là PRIVATE, chỉ những ai được cấp quyền tường minh mới thấy kênh (FR-013). 
  - **permission\_version (bigint):** Con trỏ đóng băng bộ đệm (Cache fencing watermark) ở cấp độ kênh. Khi Admin sửa quyền riêng của kênh này, chỉ permission\_version của kênh này tăng lên, giúp vô hiệu hóa cache quyền của đúng kênh đó mà không làm ảnh hưởng tới các kênh khác trong cùng server. 
  - **last\_message\_id & message\_count:** Lưu tham chiếu logic (không có Foreign Key vật lý) sang Context **03 Messaging** để hiển thị nhanh số lượng tin nhắn ước tính và tin nhắn mới nhất mà không cần JOIN chéo database. 
  - **slowmode\_seconds & retention\_days:** Cấu hình giới hạn tốc độ gửi tin (chống spam) và số ngày tự động xóa tin nhắn cũ theo gói cước của kênh. 
- **Thiết kế Index:**
  - UNIQUE(community\_id, slug): Đảm bảo trong một server không có 2 kênh trùng đường dẫn tên. 
  - INDEX(community\_id, category\_id, position, id) (Phục vụ Access Pattern **AP-03**): Giúp dựng toàn bộ cây thư mục kênh của server trong một lần đọc tuần tự trên Leaf Pages của B-Tree. 

### **7. channel\_permission\_overrides**
Explicit allow/deny per role or member

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**channel\_id**|uuid FK|Target|
|**community\_id**|uuid FK|Tenant|
|**principal\_type**|principal\_type|Role/Member|
|**principal\_id**|uuid|Role/membership ID|
|**allow\_bits**|bit(128)|Allow|
|**deny\_bits**|bit(128)|Deny|
|**priority**|smallint|Override order|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: channels 1:N

Indexes (candidate DDL): UNIQUE(channel\_id,principal\_type,principal\_id); INDEX(community\_id,principal\_type,principal\_id)

Invariants / constraints: CHECK NOT (allow & deny overlap); ACL version bump

Access patterns: fetch principal overrides

Bài toán này thực chất là một mẫu thiết kế kinh điển trong kỹ thuật phần mềm có tên là **Polymorphic Association (Liên kết Đa hình)**. 

Để hiểu *"nó thể hiện được gì"* và *"tại sao kiến trúc sư lại thiết kế như vậy"*, hãy nhìn từ góc độ nghiệp vụ thực tế đến tư duy đánh đổi kỹ thuật. 

\


**1. Bản chất bài toán thực tế (Vấn đề nghiệp vụ)**

Hãy tưởng tượng bạn đang quản trị kênh chat #do-an-tot-nghiep: 

\


- Bạn muốn cấu hình:

\


- Cho phép **Role** @GiangVien vào đọc và chat. 

- Cấm **Role** @SinhVien chat. 

- Nhưng bạn muốn đặc cách cho **Cá nhân sinh viên** Khai được vào chat (dù Khải vẫn mang role @SinhVien). 

Ở đây, bạn thấy có 2 đối tượng nhận quyền:

\


- **Role** @GiangVien → Đại diện cho **một nhóm người** (Role). 

- **Sinh viên** Khai → Đích danh **một người cụ thể** (Member). 

Cả hai đối tượng này tuy khác nhau về mặt bản chất, nhưng khi đứng trước kênh chat, chúng **có chung chính xác một nhu cầu dữ liệu**:

\


Đều cần một bộ allow\_bits (các quyền được bật) và deny\_bits (các quyền bị cấm) áp dụng riêng cho kênh đó. 

Trong lý thuyết bảo mật hệ thống, người ta gọi chung những thứ có thể được cấp quyền (User, Group, Role, Service Account) bằng một thuật ngữ là: **Security Principal (Chủ thể Bảo mật)**. 

\


**2. Nếu không làm như vậy thì làm thế nào? (So sánh 3 cách tiếp cận)**

Để lưu trữ cấu hình trên, bạn chỉ có 3 cách thiết kế cơ sở dữ liệu:

\


**Cách 1: Tách thành 2 bảng riêng biệt**

- Bảng 1: channel\_role\_overrides(channel\_id, role\_id, allow\_bits, deny\_bits)

- Bảng 2: channel\_member\_overrides(channel\_id, membership\_id, allow\_bits, deny\_bits)

- **Hậu quả:**

\


- Mỗi khi người dùng bấm vào một kênh chat, server phải chạy **2 câu truy vấn vào 2 bảng khác nhau** (hoặc viết câu lệnh UNION ALL phức tạp) để gom các cấu hình lại. 

- Code xử lý phân quyền bị trùng lặp (duplicate logic) cho cả 2 bảng.

- Tốn thêm tài nguyên quản lý index, migration, và bộ nhớ đệm. 

**Cách 2: Gộp 1 bảng nhưng dùng 2 cột Foreign Key (Nullable)**

- Bảng: channel\_permission\_overrides(channel\_id, role\_id, membership\_id, allow\_bits, deny\_bits)

- **Hậu quả:**

\


- Dòng nào cấu hình cho Role thì cột membership\_id bị bỏ trống (NULL).

- Dòng nào cấu hình cho Member thì cột role\_id bị bỏ trống (NULL).

- Bảng chứa đầy giá trị NULL. Nếu sau này hệ thống mở rộng thêm một đối tượng thứ 3 (ví dụ: cấp quyền riêng cho bot\_id hay webhook\_id), bạn lại phải ALTER TABLE thêm một cột NULL nữa. 

**Cách 3: Cơ chế Đa hình (candidate của Community, chưa triển khai)**

Dùng cặp principal\_type (chỉ rõ đây là loại gì: 'ROLE' hay 'MEMBER') và principal\_id (chứa UUID của đối tượng đó). 

\


- **Ưu điểm vượt trội:**

\


- Toàn bộ cấu hình quyền của một kênh chat nằm gọn trong **1 bảng duy nhất, 1 cấu trúc chuẩn hóa, không có cột rác nào bị** NULL. 

- Muốn mở rộng thêm loại đối tượng mới? Chỉ cần thêm giá trị vào Enum principal\_type mà không cần sửa cấu trúc bảng (Zero DDL changes). 

**3. Thiết kế này "thể hiện được điều gì" trong tư duy Kiến trúc sư?**

Nhìn vào bảng này, nó thể hiện 3 tư duy kỹ thuật ở trình độ cao: 

\


**Thể hiện 1: Tư duy Hướng miền (Domain-Driven Design - DDD)**

Kiến trúc sư không coi Role và Member là 2 thứ hoàn toàn xa lạ. Họ đã trừu tượng hóa chúng thành một khái niệm miền duy nhất: **"Security Principal"**. Bảng này không quan tâm bạn là ai, nó chỉ quan tâm: *"Chủ thể có ID này được phép làm gì (*allow\_bits*) và bị cấm làm gì (*deny\_bits*) trong kênh này?"* 

\


**Thể hiện 2: Candidate read path — cần benchmark**

Query dưới đây chỉ đọc overrides của channel; chưa đủ để kết luận quyền hiệu lực nếu thiếu membership, ban, role state và policy version. Query count và latency của toàn bộ authorization path cần được đo:

\


SQL

SELECT principal\_type, principal\_id, allow\_bits, deny\_bits 

FROM community.channel\_permission\_overrides 

WHERE channel\_id = :channel\_id;

Chi phí đọc overrides và tính bitset phụ thuộc số principal, index, cache và concurrency. Chưa có số đo microsecond hoặc bằng chứng hỗ trợ 50K RPS; benchmark phải bao gồm toàn bộ kiểm tra quyền và giới hạn tài nguyên.

\


**Thể hiện 3: Bản lĩnh Đánh đổi kỹ thuật (Engineering Trade-off)**

Tại sao ở trên lại nói: *"PostgreSQL không thể tạo Foreign Key vật lý cho cột này"*? 

\


- Vì trong chuẩn SQL, một cột khóa ngoại chỉ có thể trỏ cố định tới **1 bảng duy nhất**. Cột principal\_id lúc thì trỏ sang bảng community\_roles, lúc thì trỏ sang bảng community\_memberships, nên PostgreSQL chịu thua, không hỗ trợ ràng buộc REFERENCES tự động. 

- **Đánh đổi:** Chấp nhận bỏ tính năng kiểm tra khóa ngoại tự động của cơ sở dữ liệu để đổi lấy sự tinh gọn của dữ liệu và tốc độ truy vấn cao. 

**4. Vậy không có Foreign Key thì xử lý rác dữ liệu thế nào?**

Bạn có thể sẽ lo: *"Nếu xóa Role* @SinhVien *đi, thì các dòng override của Role đó trong bảng này có bị mồ côi (dữ liệu rác) không?"*


Câu trả lời là **CÓ**, nếu bạn để Database tự xử lý. Nhưng trong kiến trúc phân tán như GLITCH, tính toàn vẹn này được **chuyển giao cho tầng Ứng dụng (Application Service) và Domain Events chịu trách nhiệm**: 

\


1. Khi Admin bấm xóa Role, service Community là owner của role/membership/channel overrides theo GL-ADR-002; transaction nội bộ dưới đây là candidate:

\


1. Xóa bản ghi trong community\_roles. 

1. Tiện tay chạy luôn lệnh dọn rác (tận dụng Index 2 đã phân tích trước đó): 

\


SQL

DELETE FROM community.channel\_permission\_overrides 

WHERE community\_id = :cid AND principal\_type = 'ROLE' AND principal\_id = :role\_id;

1. Candidate khác là phát Domain Event RoleDeleted qua Transactional Outbox để dọn dữ liệu dẫn xuất bất đồng bộ. Không dùng cleanup trễ làm cơ chế duy nhất thu hồi quyền: evaluator phải loại principal đã bị xóa/vô hiệu hóa. Transaction boundary, race với permission check và revocation bound cần được chốt trước implementation; xem [Design review](../database/design-review.md).

Tóm lại, thiết kế này thể hiện sự **thực dụng**: gom nhóm các đối tượng có cùng bản chất hành vi vào một nơi để tối ưu hiệu năng đọc và đơn giản hóa thuật toán kiểm tra quyền, chấp nhận tự quản lý tính toàn vẹn bằng code ứng dụng thay vì dựa dẫm vào Foreign Key cứng của DB. 

### **8. community\_invites**
Invitation with bounded uses

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**community\_id**|uuid FK|Tenant|
|**code\_hash**|bytea|Never raw invite code|
|**created\_by\_user\_id**|uuid|Issuer|
|**channel\_id**|uuid FK|Optional landing|
|**expires\_at**|timestamptz|Expire|
|**max\_uses**|integer|Bound|
|**used\_count**|integer|Atomic guard|
|**state**|invite\_state|Active/Revoked/Expired|
|**revoked\_at**|timestamptz|Revoked|
|**require\_approval**|boolean|Policy|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: communities 1:N

Indexes (candidate DDL): UNIQUE(code\_hash); INDEX(community\_id,state,expires\_at)

Invariants / constraints: UPDATE ... SET used\_count=used\_count+1 WHERE used\_count<max\_uses

Access patterns: resolve invite token; admission

**1. Bảng community\_invites (Cấu hình và Hạn mức Lời mời)**

- **Tại sao lại lưu code\_hash (bytea) mà không lưu chuỗi mã mời thô?**
  - Theo yêu cầu **FR-010**, đường dẫn mời phải là tham chiếu chống rò rỉ (*leak-safe reference*). 
  - Nếu kẻ xấu hoặc một nhân viên nội bộ có quyền đọc bảng database (hoặc đọc file backup/log), nếu lưu mã mời dạng văn bản rõ (plaintext), họ có thể lấy mã đó để phát tán hoặc tự ý đột nhập vào các cộng đồng riêng tư. 
  - Khi chỉ lưu mã băm code\_hash, không ai đọc DB mà biết được link mời thật là gì; nhưng khi người dùng gửi mã mời lên API, server chỉ cần băm mã đó ra và tra cứu qua chỉ mục UNIQUE(code\_hash) mất OlogN. 
- **Chỉ mục dọn dẹp và quản trị:** INDEX(community\_id, state, expires\_at) giúp Admin liệt kê danh sách các link mời đang còn hiệu lực (ACTIVE) trong server, đồng thời giúp worker nhanh chóng quét các link đã quá hạn (expires\_at <= NOW()) để chuyển sang EXPIRED. 

### **9. invite\_redemptions**
Join dedup/audit

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**invite\_id**|uuid FK|Invite|
|**redeemer\_user\_id**|uuid|Identity ref|
|**membership\_id**|uuid FK|Resolved membership|
|**redeemed\_at**|timestamptz|Consumed|
|**idempotency\_key**|uuid|Retry key|
|**result**|invite\_result|Accepted/Denied|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: invites 1:N

Indexes (candidate DDL): UNIQUE(invite\_id,redeemer\_user\_id); UNIQUE(idempotency\_key)

Invariants / constraints: Same invite user counted once

Access patterns: audit invite usage

**Tại sao phải tách riêng bảng này mà không chỉ cộng used\_count + 1 ở bảng trên?**

1. **Chống một người làm cạn kiệt số lượt mời (Invariant: *"Same invite user counted once"*):** Nếu một link mời chỉ có 5 lượt dùng (max\_uses = 5), nếu không có bảng này, 1 người dùng duy nhất bấm vào link 5 lần sẽ làm hết sạch cả 5 lượt! Nhờ chỉ mục UNIQUE(invite\_id, redeemer\_user\_id), hệ thống đảm bảo mỗi người dùng chỉ tiêu tốn đúng 1 slot của link mời đó. 
1. **Chống lỗi mạng bấm đúp:** Chỉ mục UNIQUE(idempotency\_key) đảm bảo khi điện thoại chập chờn gửi lại request chấp nhận lời mời, hệ thống trả về kết quả cũ mà không báo lỗi. 
1. **Truy vết an toàn (Security Forensic):** Khi phát hiện một đàn tài khoản clone/bot tràn vào phá hoại server (Invitation Abuse - Chương 10.3), Admin truy vấn bảng này để biết chính xác những tài khoản nào đã chui vào từ chiếc link mời nào để thu hồi link và khóa toàn bộ nhóm đó.

### **10. member\_ban\_records**
Ban history even after unban

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**community\_id**|uuid FK|Tenant|
|**user\_id**|uuid|Subject|
|**actor\_user\_id**|uuid|Moderator|
|**reason**|text|Restricted|
|**starts\_at**|timestamptz|Effective|
|**ends\_at**|timestamptz|Optional|
|**revoked\_at**|timestamptz|Revocation|
|**status**|ban\_state|Active/Revoked/Expired|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: communities 1:N

Indexes (candidate DDL): INDEX(community\_id,user\_id,status); partial unique active ban per community+user

Invariants / constraints: Cannot be active twice

Access patterns: validate ban, moderation history

Giải quyết bài toán mất lịch sử sau khi Unban:Bảng community\_memberships chỉ phản ánh trạng thái hiện tại của thành viên (mỗi người chỉ có 1 dòng duy nhất do UNIQUE(community\_id, user\_id)).   Nếu một kẻ gây rối bị cấm 3 ngày, sau khi hết 3 ngày (hoặc được gỡ cấm - Unban) và tham gia lại server, trạng thái trên community\_memberships quay về ACTIVE và các trường ban\_reason cũ bị xóa đè. Lúc này, các Moderator sẽ mất sạch lịch sử "tiền án tiền sự" của người đó (không biết người này đã từng bị cấm 5 lần trước đó)!   Bảng member\_ban\_records sinh ra để lưu trữ toàn bộ lịch sử các lần bị cấm (1:N) ngay cả sau khi người đó đã được gỡ cấm ("Ban history even after unban").   Các thuộc tính cốt lõi: Lưu rõ đối tượng bị cấm (user\_id), người ra lệnh cấm (actor\_user\_id), lý do (reason), thời điểm bắt đầu (starts\_at), kết thúc (ends\_at), thời điểm gỡ sớm (revoked\_at), và trạng thái lệnh cấm (ACTIVE, REVOKED, EXPIRED).   

![](Aspose.Words.0c10f2cb-c87e-4eb6-bc19-aadeae93b523.001.png)
### **11. ownership\_transfers**
Two-party transfer state machine

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**community\_id**|uuid FK|Tenant|
|**from\_user\_id**|uuid|Owner|
|**to\_user\_id**|uuid|Recipient|
|**state**|transfer\_state|Pending/Accepted/Expired/Cancelled|
|**expires\_at**|timestamptz|TTL|
|**accepted\_at**|timestamptz|Accepted|
|**reauth\_proof\_hash**|bytea|No secret|
|**request\_id**|uuid|Idempotency|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: communities 1:N

Indexes (candidate DDL): UNIQUE(community\_id) WHERE state=PENDING; UNIQUE(request\_id)

Invariants / constraints: Owner change transaction + event

Access patterns: open transfer by community
### **12. access\_policy\_audit**
Evidence of authorization changes

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**community\_id**|uuid FK|Tenant|
|**resource\_type**|resource\_type|Resource|
|**resource\_id**|uuid|Target|
|**actor\_user\_id**|uuid|Actor|
|**action**|policy\_action|Change type|
|**before\_hash**|bytea|Change fingerprint|
|**after\_hash**|bytea|Change fingerprint|
|**policy\_version**|bigint|Watermark|
|**reason**|text|Reason|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: community 1:N

Indexes (candidate DDL): INDEX(community\_id,created\_at DESC); INDEX(resource\_type,resource\_id,created\_at DESC)

Invariants / constraints: No secrets stored in diff

Access patterns: incident audit
## **03 Messaging**
13 entities. Field format: attribute / PostgreSQL type / ý nghĩa. Nullable phải được quyết định bởi state machine; các optional được diễn giải trong column description, không coi tất cả NOT NULL.
### **1. channel\_sequences**
Critical committed order allocator

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**channel\_id**|uuid|Logical community channel|
|**community\_id**|uuid|Tenant|
|**last\_seq**|bigint|Committed sequence|
|**epoch**|integer|Fencing generation|
|**updated\_at\_source**|timestamptz|Sequence allocated|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: One per channel

Indexes (candidate DDL): UNIQUE(channel\_id)

Invariants / constraints: Row lock bottleneck documented; no gaps guarantee only if allocation same transaction

Access patterns: allocate seq via UPDATE RETURNING

**PHẦN 1: THỰC THỂ channel\_sequences — BỘ CẤP PHÁT THỨ TỰ BẢN TIN**

Bảng này không lưu tin nhắn, nó chỉ lưu một bộ đếm số nguyên tăng dần cho từng kênh chat. Mỗi kênh chat trong toàn bộ hệ thống GLITCH sẽ có **duy nhất một dòng** trong bảng này. 

+-----------------------------------------------------------------------------------+

|                        BẢNG messaging.channel\_sequences                           |

+-----------------------------------------------------------------------------------+

|  id (PK)                  | UUIDv7 định danh bản ghi                              |

|  channel\_id               | UUID định danh kênh chat (Logic ref sang Context 02)  |

|  community\_id             | UUID định danh server (Tenant boundary)               |

|  last\_seq                 | bigint - Số thứ tự tin nhắn đã commit gần nhất        |

|  epoch                    | integer - Thế hệ chu kỳ fencing (Chống Split-Brain)   |

|  updated\_at\_source        | timestamptz - Thời điểm cấp phát sequence gần nhất    |

|  version                  | bigint - Khóa lạc quan (Optimistic Locking)           |

+-----------------------------------------------------------------------------------+

|  INDEX:                   | UNIQUE(channel\_id)                                    |

+-----------------------------------------------------------------------------------+

**1. Tại sao không dùng created\_at hay BIGSERIAL / AUTO\_INCREMENT toàn cục?**

- **Thất bại của thời gian vật lý (created\_at):** Đồng hồ phần cứng giữa các cụm máy chủ không bao giờ khớp nhau tuyệt đối (hiện tượng **Clock Skew / Clock Drift**). Nếu Server A nhận câu hỏi lúc 00:00:00.005 nhưng đồng hồ chạy chậm 10ms, còn Server B nhận câu trả lời lúc 00:00:00.007 nhưng đồng hồ chạy chuẩn, câu trả lời sẽ có timestamp nhỏ hơn câu hỏi! Kết quả là trên giao diện, câu trả lời nhảy lên trước câu hỏi. 
- **Thất bại của AUTO\_INCREMENT toàn cục:** Nếu dùng chung một bộ đếm ID tự tăng cho toàn bộ database:
  - Kênh của bạn nhận được tin số 1, tin tiếp theo lại là tin số 150 (vì các kênh khác đã lấy mất các số từ 2 đến 149). 
  - Khi client bị mất mạng và kết nối lại, client thấy nhảy từ số 1 lên 150 thì **không thể biết được mình bị mất 149 tin nhắn trong kênh này, hay là do các kênh khác tạo ra**. 
- **Giải pháp của channel\_sequences:** Cung cấp **Số thứ tự nguyên tử liên tục, đơn điệu tăng dần trên từng kênh riêng biệt (1, 2, 3, 4...)**. Client chỉ cần lưu con trỏ last\_contiguous\_seq: nếu đã nhận tin số 4 mà đột nhiên nhận tin số 6, client biết chắc chắn mình đã bị rớt mất tin số 5 và gọi API để lấy bù (Gap Detection). 

**2. Cơ chế cấp phát bên dưới Database (Atomic Seq Allocation)**

Khi có tin nhắn mới, Go service thực thi câu lệnh SQL trực tiếp: 

SQL

UPDATE messaging.channel\_sequences 

SET last\_seq = last\_seq + 1, updated\_at\_source = NOW()

WHERE channel\_id = :channel\_id 

RETURNING last\_seq;

- **Bản chất:** Câu lệnh UPDATE này tự động khóa độc quyền dòng của kênh đó trong PostgreSQL cho đến khi transaction kết thúc. Không một tiến trình nào khác có thể chen ngang lấy trùng số last\_seq. 
- **Không bao giờ bị "thủng lỗ" (No-Gaps Invariant):** Vì lệnh cấp phát channel\_sequences nằm trong **cùng một ACID Transaction** với lệnh chèn tin nhắn vào bảng messages, nếu việc lưu tin nhắn bị lỗi rollback, bộ đếm cũng tự động rollback theo. Dãy số thứ tự của kênh luôn được đảm bảo liền mạch. 

**3. Cột epoch dùng để làm gì?**

- epoch là cơ chế **Fencing Generation (Thế hệ khóa phân tán)**. 
- Khi hệ thống mở rộng, nếu một kênh chat triệu thành viên (Hot Channel) chuyển từ việc cấp sequence bằng Database sang cơ chế cấp sequence bằng bộ nhớ RAM (In-Memory Sequencer Worker chạy Go), epoch sẽ tăng lên để vô hiệu hóa mọi worker cũ bị lag mạng, ngăn chặn lỗi não đôi (Split-Brain / Hai node cùng tranh quyền cấp sequence). 

**4. Thách thức "Hot Channel" và Sự đánh đổi kiến trúc (ADR-006)**

- Khi một kênh có 50.000 người cùng bấm chat liên tục trong một buổi chung kết bóng đá, hàng ngàn lệnh UPDATE channel\_sequences sẽ lao vào cùng 1 dòng duy nhất. 
- **Hậu quả:** PostgreSQL bị nghẽn khóa dòng (Row-level lock contention). Các request phải xếp hàng tuần tự (Serialized Hotspot). 
- **Tài liệu nêu rõ:** Đây là **sự đánh đổi có chủ đích (Intentional Trade-off)** để đổi lấy tính đúng đắn tuyệt đối về thứ tự tin nhắn. Hệ thống không thể giải quyết bằng cách "tăng thêm Kafka partition" bừa bãi, vì muốn giữ thứ tự cho 1 kênh thì mọi tin nhắn của kênh đó bắt buộc phải đi tuần tự qua cùng 1 phân vùng/khóa. 

### **2. messages**
Durable canonical message with edits/tombstones

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**community\_id**|uuid|Tenant|
|**channel\_id**|uuid|Channel|
|**channel\_seq**|bigint|Committed per-channel ordering|
|**author\_user\_id**|uuid|Sender|
|**client\_message\_id**|uuid|Client dedup|
|**body\_text**|text|Sanitized/plain canonical|
|**body\_format**|message\_format|Plain/Markdown|
|**reply\_to\_message\_id**|uuid|Logical self reference|
|**thread\_root\_message\_id**|uuid|Logical root|
|**kind**|message\_kind|User/System|
|**status**|message\_status|Active/Deleted/Hidden|
|**content\_revision**|integer|Monotonic edit revision|
|**edited\_at**|timestamptz|When edited|
|**deleted\_at**|timestamptz|Tombstone|
|**delete\_reason**|delete\_reason|Moderation/User/Retention|
|**pinned\_at**|timestamptz|Optional pin|
|**attachments\_count**|smallint|Projection|
|**expires\_at**|timestamptz|Retention|
|**moderation\_state**|moderation\_state|Visible/Pending/Restricted|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: messages 1:N revisions/reactions/attachments/mentions

Indexes (candidate DDL): UNIQUE(channel\_id,channel\_seq); UNIQUE(channel\_id,author\_user\_id,client\_message\_id); INDEX(channel\_id,channel\_seq DESC) INCLUDE(id,author\_user\_id,created\_at,status); INDEX(author\_user\_id,created\_at DESC)

Invariants / constraints: Partition nuance: global uniqueness across time partitions requires partition-key alignment or separate dedup registry

Access patterns: recent history / after\_seq / retries

**1. Cơ chế Chống gửi trùng lặp (Idempotency) với client\_message\_id**

- **Bài toán:** Điện thoại người dùng bấm gửi tin nhắn qua sóng 4G chập chờn. Máy chủ đã ghi nhận tin nhắn thành công, nhưng gói tin phản hồi HTTP 201 trên đường bay về điện thoại bị đứt sóng. Ứng dụng điện thoại tưởng lỗi nên tự động gửi lại đúng tin nhắn đó một lần nữa (Retry). 
- **Cách giải quyết:**
  - Điện thoại trước khi gửi phải tự tạo một mã định danh duy nhất: client\_message\_id (UUIDv4/ULID). 
  - Database thiết lập ràng buộc:

SQL

UNIQUE(channel\_id, author\_user\_id, client\_message\_id)

- Khi gói tin retry bay tới, PostgreSQL phát hiện trùng cặp 3 khóa này và kích hoạt cơ chế Idempotent: **Không ghi dòng mới, mà trả về đúng bản ghi cũ đã lưu trước đó kèm mã HTTP 200/201**. Người dùng không bao giờ bị hiện tượng nhân đôi tin nhắn (kịch bản kiểm thử F-001). 

**2. Cơ chế Sửa tin và Xóa tin (Revisions & Tombstones)**

- **Khi sửa tin nhắn (Edit Message):**
  - Không ghi đè thẳng tay làm mất dấu vết. 
  - Cột content\_revision tăng từ 1 lên 2. Nội dung cũ được đẩy sang bảng message\_revisions để kiểm toán. 
  - Cột version tăng lên để bảo vệ chống việc hai thiết bị của cùng một người cùng sửa tin một lúc (kịch bản lỗi F-017). 
- **Khi xóa tin nhắn (Delete Message - Tombstone Pattern):**
  - **Tuyệt đối không chạy lệnh DELETE FROM messages**. Xóa cứng dòng dữ liệu sẽ tạo ra "lỗ hổng" trong chuỗi sequence và làm đứt gãy các tin nhắn đang trỏ reply\_to vào nó. 
  - Hệ thống chuyển status = 'DELETED', gán deleted\_at = NOW(), làm rỗng trường body\_text và phát ra sự kiện MessageTombstoned. 
  - Trên giao diện, người dùng thấy nhãn *"Tin nhắn này đã bị xóa"*. Chỉ mục trên Elasticsearch và Vector Embeddings nhận sự kiện này sẽ tự động xóa bản chiếu tìm kiếm để không bị lộ thông tin đã xóa (kịch bản F-018). 

**PHẦN 3: BẢN THIẾT KẾ 4 CHỈ MỤC CỦA BẢNG messages (DƯỚI GÓC ĐỘ VẬT LÝ DATABASE)**

Tài liệu File 03 chỉ định chính xác 4 chỉ mục cho bảng messages: 

+----------------------------------------------------------------------------------------------------+

| 1. UNIQUE(channel\_id, channel\_seq)                                                                 |

| 2. UNIQUE(channel\_id, author\_user\_id, client\_message\_id)                                           |

| 3. INDEX(channel\_id, channel\_seq DESC) INCLUDE(id, author\_user\_id, created\_at, status)            |

| 4. INDEX(author\_user\_id, created\_at DESC)                                                          |

+----------------------------------------------------------------------------------------------------+

**Chỉ mục 1: UNIQUE(channel\_id, channel\_seq)**

- **Mục đích:** Đảm bảo toàn vẹn toán học. Trong cùng một kênh chat, **tuyệt đối không bao giờ có 2 tin nhắn mang cùng một số thứ tự channel\_seq**. 

**Chỉ mục 2: UNIQUE(channel\_id, author\_user\_id, client\_message\_id)**

- **Mục đích:** Đảm bảo tính Idempotent cho luồng ghi (SendMessage) đã giải thích ở trên. 
- Cột channel\_id đặt đầu tiên để gom cụm dữ liệu kiểm tra trùng lặp theo từng kênh. 

**Chỉ mục 3: INDEX(channel\_id, channel\_seq DESC) INCLUDE(id, author\_user\_id, created\_at, status)**

Đây là covering index candidate cho **DB-AP-05** (channel history). Tỷ trọng history 70% là giả định workload; phải so sánh lợi ích với unique index `(channel_id, channel_seq)` hiện có trong candidate, tránh index dư thừa trước khi có query plan:

SQL

SELECT id, channel\_seq, author\_user\_id, created\_at, status 

FROM messaging.messages 

WHERE channel\_id = :cid AND channel\_seq < :before\_seq 

ORDER BY channel\_seq DESC 

LIMIT 50;

- **Tại sao lại có mệnh đề INCLUDE?**
  - Trong cây B-Tree, 2 cột (channel\_id, channel\_seq DESC) là **Key Columns** tạo nên cấu trúc tìm kiếm và phân nhánh. 
  - 4 cột trong INCLUDE(...) được gắn kèm vào các trang lá (Leaf Pages) dưới dạng dữ liệu mang theo (Payload). 
- **Kích hoạt cơ chế Index-Only Scan:**
  - Query được index bao phủ có thể dùng index-only scan; nếu visibility map chưa đủ thì vẫn cần heap fetches. Không có bảo đảm zero I/O. [PostgreSQL — index-only scans](https://www.postgresql.org/docs/18/indexes-index-only-scans.html).
  - Latency phải đo trên dataset và runtime đã pin; index không chứng minh đạt SLO P99 ≤300 ms.
- **Tại sao KHÔNG đưa body\_text vào INCLUDE?**
  - Body lớn làm tăng dung lượng index và chi phí ghi; chỉ cân nhắc INCLUDE sau khi đo. Không có hệ số phình cố định. Query lấy body vẫn cần đọc dữ liệu ngoài covering index trên.

**Chỉ mục 4: INDEX(author\_user\_id, created\_at DESC)**

- Phục vụ cho tính năng tìm kiếm: *"Xem tất cả các tin nhắn gần đây của một người dùng"* hoặc phục vụ cho tiến trình kiểm duyệt an toàn (Trust & Safety) khi cần quét hành vi spam của một tài khoản vi phạm. 

**PHẦN 4: VÒNG ĐỜI MỘT TIN NHẮN (THE TRANSACTION FLOW)**

Khi người dùng bấm "Gửi", hai thực thể này phối hợp chặt chẽ trong **một Database Transaction duy nhất**: 

[ CLIENT ] ──( 1. Gửi: client\_msg\_id, channel\_id, content )──> [ glitch-messaging ]

`                                                                       `│

`                                        `┌──────────────────────────────┴──────────────────────────────┐

`                                        `│ BẮT ĐẦU TRANSACTION ACID (PostgreSQL)                        │

`                                        `│                                                             │

`                                        `│ 2. Khóa và tăng bộ đếm sequence:                            │

`                                        `│    UPDATE messaging.channel\_sequences                       │

`                                        `│    SET last\_seq = last\_seq + 1 WHERE channel\_id = :cid      │

`                                        `│    RETURNING last\_seq;  ──> Cấp được số (ví dụ: 105)        │

`                                        `│                                                             │

`                                        `│ 3. Chèn tin nhắn mới với channel\_seq = 105:                 │

`                                        `│    INSERT INTO messaging.messages (...)                     │

`                                        `│    VALUES (:id, :cid, 105, :uid, :client\_msg\_id, :text...);  │

`                                        `│    (Chạm UNIQUE nếu là request gửi đúp -> Rollback an toàn) │

`                                        `│                                                             │

`                                        `│ 4. Chèn sự kiện vào bảng Outbox (Cùng Transaction):         │

`                                        `│    INSERT INTO messaging.outbox\_events                      │

`                                        `│    VALUES (:event\_id, 'MessageCommitted', payload\_json...);  │

`                                        `│                                                             │

`                                        `│ 5. COMMIT TRANSACTION!                                      │

`                                        `└──────────────────────────────┬──────────────────────────────┘

`                                                                       `│

[ CLIENT ] <──( 6. Trả về HTTP 201 Created: id, seq=105, time )────────┤

`                                                                       `▼

`                                                          `[ Outbox Relay Worker ]

`                                                                       `│

`                                        `┌──────────────────────────────┴──────────────────────────────┐

`                                        `│ Phát tán bất đồng bộ:                                       │

`                                        `│ • Đẩy sang glitch-realtime -> WebSocket phát cho người khác │

`                                        `│ • Đẩy sang SQS -> Worker index sang Elasticsearch / ELK     │

`                                        `│ • Đẩy sang AI Worker -> Phân tích rủi ro / Anti-Spam        │

`                                        `└─────────────────────────────────────────────────────────────┘

Nhờ sự phân định rạch ròi: channel\_sequences chịu trách nhiệm về **tính thứ tự nghiêm ngặt**, còn messages chịu trách nhiệm về **tính bền vững và hiệu năng truy vấn**, hệ thống GLITCH đảm bảo dữ liệu không bao giờ bị xáo trộn hay thất lạc ngay cả khi đối mặt với bão kết nối mạng. 

**PHẦN 1: client\_message\_id — VÌ SAO KHÔNG THỪA THÃI VÀ "GỬI TRÙNG" XẢY RA THẾ NÀO?**

Sự băn khoăn của bạn rất tự nhiên vì đang hiểu chữ *"mỗi lần gửi"* là **mỗi lần bạn gõ một câu chat mới**.

Trong kỹ thuật phân tán, "gửi trùng" (Duplicate Submission / Double Send) **không phải** là việc bạn gõ câu "A" rồi gõ tiếp câu "B". Gửi trùng là việc **cùng một tin nhắn duy nhất "A" bị truyền qua mạng nhiều hơn một lần do mạng chập chờn hoặc do giao diện bấm nhầm**. 

**1. Kịch bản thực tế: Tin nhắn bị "gửi trùng" như thế nào?**

Hãy hình dung bạn đang đi thang máy hoặc ngồi trên xe buýt qua vùng sóng 4G yếu: 

[ Điện thoại ]                                                  [ Server GLITCH ]

`      `│                                                                 │

`      `│ 1. Gửi tin "Alo": POST /messages (kèm client\_message\_id="X")    │

`      `├────────────────────────────────────────────────────────────────>│ (Server nhận được)

`      `│                                                                 │ Ghi vào Postgres: OK!

`      `│                                                                 │ Đã lưu vào đĩa cứng!

`      `│                                                                 │

`      `│ 2. Server gửi phản hồi: HTTP 201 Created                        │

`      `│< - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - -┤ 

`      `│   (RỚT MẠNG 4G! Gói tin phản hồi bị mất giữa đường!)         │

`      `│                                                                 │

`      `▼                                                                 │

[ Điện thoại chờ 5 giây ]                                               │

\- Không nhận được HTTP 201 từ Server.                                   │

\- Thư viện mạng (Axios/Fetch/Mobile SDK) báo lỗi: "Network Timeout"!  │

\- Ứng dụng điện thoại nghĩ rằng: "Chắc nghẽn mạng, tin chưa tới server".│

\- Cơ chế Auto-Retry tự động gửi lại CHÍNH XÁC tin nhắn đó lần thứ 2:  │

`      `│                                                                 │

`      `│ 3. Gửi lại: POST /messages (VẪN DÙNG client\_message\_id="X")     │

`      `├────────────────────────────────────────────────────────────────>│ (Server nhận lần 2)

Bây giờ hãy so sánh 2 trường hợp:

- **Trường hợp A: KHÔNG CÓ client\_message\_id (hoặc mỗi lần retry client lại tự sinh ID mới):**
  - Server nhận được request thứ 2, thấy nội dung là "Alo", tưởng là một tin nhắn mới hoàn toàn. 
  - Server lại chèn thêm một dòng mới vào Database. 
  - **Hậu quả:** Bạn chỉ bấm gửi đúng 1 câu "Alo", nhưng trong khung chat của bạn và bạn bè tự nhiên **hiện ra 2 dòng "Alo" y hệt nhau**! Đây là lỗi "tin nhắn lặp" cực kỳ phổ biến trên các app chat kém chất lượng. 
- **Trường hợp B: CÓ client\_message\_id (Cơ chế Idempotency của GLITCH):**
  - Điện thoại chỉ sinh client\_message\_id = "X" **một lần duy nhất** khi bạn bấm nút gửi. Cho dù có phải retry 10 lần vì rớt mạng, cả 10 lần gửi đó đều mang chung mã client\_message\_id = "X". 
  - Khi Server nhận request lần 2, Database chạm ràng buộc: 

SQL

UNIQUE(channel\_id, author\_user\_id, client\_message\_id)

- PostgreSQL chặn lại ngay: *"Tin này đã lưu rồi!"* Server không tạo dòng mới mà chỉ lấy đúng bản ghi đã lưu từ lần 1 trả về mã HTTP 200/201 cho điện thoại. 
- Điện thoại nhận được, chuyển trạng thái từ *"Đang gửi..."* sang *"Đã gửi"*. Trong phòng chat **chỉ có duy nhất 1 tin nhắn**, không bao giờ bị nhân đôi (Kịch bản kiểm thử F-001). 

**2. Việc sinh client\_message\_id có thừa thãi không?**

- **Về tài nguyên máy:** Một chuỗi UUIDv4 hoặc ULID chỉ tốn **16 bytes** bộ nhớ và CPU điện thoại tạo ra nó trong **vài phần triệu giây (nanoseconds)**.
- **Giá trị mang lại:** Đổi lấy 16 bytes đó, bạn giải quyết triệt để bài toán **Idempotency (Tính bất biến khi gọi lại nhiều lần)** trong hệ thống phân tán. Bạn không cần phải lo lắng người dùng bấm nút gửi 2 lần liên tiếp (double click), không sợ mạng chập chờn, không sợ app retry làm nát database. 

**PHẦN 2: channel\_sequences LÀ GÌ VÀ VÌ SAO NÓ LÀ "VŨ KHÍ SỐNG CÒN"?**

Nhiều người thường nghĩ: *"Trong bảng messages đã có thời gian created\_at (timestamp) và có id rồi, tại sao phải đẻ thêm cái bảng channel\_sequences để đánh số channel\_seq làm gì cho phức tạp?"*

Để hiểu được điều này, hãy xem sự bất lực của Timestamp và ID tự tăng toàn cục:

**1. Sự bất lực của Thời gian (created\_at)**

Trong hệ thống chịu tải cao, một kênh có thể có 50 tin nhắn được gửi trong cùng một giây. 

- Đồng hồ phần cứng của các server không bao giờ bằng nhau tuyệt đối (Clock Skew). 
- Hai tin nhắn gửi cách nhau 2 mili-giây có thể bị Server A và Server B đóng dấu thời gian ngược nhau. 
- Kết quả: Người hỏi gửi câu hỏi lúc 10:00:00.005, người trả lời gửi lúc 10:00:00.007. Nhưng vì lệch đồng hồ, máy chủ ghi câu trả lời thành 10:00:00.003. Trên màn hình chat, **câu trả lời tự nhiên bay lên nằm trên câu hỏi**! 

**2. Sự bất lực của Số tự tăng toàn cục (Global ID: 1, 2, 3...)**

Giả sử hệ thống dùng 1 bộ số tự tăng chung cho toàn sàn GLITCH:

- Kênh #bong-da nhận tin số **1**. 
- Kênh #am-nhac nhận tin số **2**. 
- Kênh #lap-trinh nhận tin số **3**. 
- Kênh #bong-da nhận tiếp tin số **4**. 

Bây giờ bạn đang ngồi xem kênh #bong-da. Bạn vừa nhận tin số **1**, một lúc sau bạn nhận tin số **4**.

Bạn nhìn thấy thiếu số 2 và 3. Lúc này bạn **hoàn toàn chịu thua không biết được**:

- Số 2 và 3 là của kênh khác?
- Hay số 2 và 3 là của kênh #bong-da này nhưng do mạng của bạn lag nên bị rơi mất giữa đường? 

**3. Bản chất của channel\_sequences: Bộ đếm Cục bộ trên từng Kênh**

channel\_sequences sinh ra để biến mỗi kênh chat thành một **cuốn sổ đánh số trang liên tục: 1, 2, 3, 4, 5... độc lập với các kênh khác**. 

- Trong kênh #bong-da: Các tin nhắn bắt buộc phải mang số thứ tự: 1, 2, 3, 4, 5...
- Trong kênh #am-nhac: Cũng có số thứ tự riêng: 1, 2, 3, 4, 5...

Bảng channel\_sequences chỉ làm đúng một nhiệm vụ: **Giữ con số cao nhất hiện tại của từng kênh**: 

Kênh #bong-da  --> last\_seq = 100

Kênh #am-nhac  --> last\_seq = 45

Khi có ai gửi tin vào #bong-da, câu lệnh chạy trong Database: 

SQL

UPDATE messaging.channel\_sequences 

SET last\_seq = last\_seq + 1 

WHERE channel\_id = 'id\_bong\_da' 

RETURNING last\_seq; -- Trả về 101!

Tin nhắn mới chèn vào bảng messages sẽ được gắn cứng số channel\_seq = 101. 

**SỨC MẠNH CỦA channel\_sequences: GIẢI QUYẾT 3 BÀI TOÁN LỚN**

**1. Phát hiện mất tin nhắn chính xác 100% (Gap Detection)**

Điện thoại của bạn đang mở kênh chat #bong-da.

- Tin nhắn gần nhất máy bạn nhận được là tin số **50**[cite: 1].
- Bạn đi qua vùng mất sóng, sau đó có mạng lại. WebSocket đẩy tới một tin nhắn mới có channel\_seq = 53. 
- Ứng dụng điện thoại so sánh ngay: Đang có số 50 mà nhận số 53 → **Chắc chắn 100% mình đã bị rơi mất tin số 51 và 52**! 
- Điện thoại không cần hỏi người dùng, tự động gửi một lệnh ngầm lên server:

HTTP

GET /channels/id\_bong\_da/messages?after\_seq=50

Server trả về đúng tin 51 và 52 để ứng dụng đắp vào chỗ trống. Bạn không bao giờ bị mất tin nhắn dù mạng có chập chờn đến đâu[cite: 1, 2]. 

**2. Đồng bộ khi mở lại ứng dụng (Reconnection & Backfill Cursor)**

Sáng hôm sau bạn ngủ dậy mở app GLITCH lên. Điện thoại chỉ cần gửi đúng 1 con số lên server:

*"Hôm qua tôi mới đọc đến tin số **1000** của kênh này, cho tôi xin những tin sau số 1000"*[cite: 1].

Server chạy lệnh:

SQL

SELECT \* FROM messaging.messages 

WHERE channel\_id = :cid AND channel\_seq > 1000 

ORDER BY channel\_seq ASC;

Tất cả các tin bạn bỏ lỡ trong lúc ngủ được tải về theo đúng thứ tự từ cũ đến mới, không sót một tin nào[cite: 1, 2].

**3. Cuộn trang mượt mà cho 50.000 Request/giây (Keyset Pagination)**

Khi bạn cuộn ngược lên trên để xem tin nhắn cũ: Thay vì bắt database chạy câu lệnh nặng nề OFFSET 5000 LIMIT 50 (quét qua 5000 dòng rồi vứt đi), hệ thống chỉ cần dùng chỉ mục B-tree (channel\_id, channel\_seq DESC): 

SQL

SELECT id, channel\_seq, author\_user\_id, body\_text 

FROM messaging.messages 

WHERE channel\_id = :cid AND channel\_seq < :cursor\_hien\_tai 

ORDER BY channel\_seq DESC 

LIMIT 50;

Keyset pagination tránh chi phí bỏ qua nhiều row của OFFSET, nhưng latency lấy 50 message phải được đo bằng EXPLAIN và tải đại diện. Không suy ra dưới 1 ms, 50K RPS hoặc P99 ≤300 ms chỉ từ cấu trúc B-tree; chưa có benchmark xác nhận.


### **3. message\_revisions**
Immutable audit of edits

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**message\_id**|uuid FK|Parent|
|**revision**|integer|Revision number|
|**editor\_user\_id**|uuid|Actor|
|**previous\_body**|text|Restricted historical content|
|**new\_body**|text|New content|
|**edit\_reason**|text|Internal|
|**edited\_at**|timestamptz|Revision timestamp|
|**moderation\_action\_id**|uuid|Safety logical ref|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: messages 1:N

Indexes (candidate DDL): UNIQUE(message\_id,revision); INDEX(message\_id,revision DESC)

Invariants / constraints: Encrypt restricted revision access

Access patterns: edit history authorized
### **4. message\_idempotency\_keys**
Dedup registry stable across partitions/retention

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**channel\_id**|uuid|Channel|
|**author\_user\_id**|uuid|Actor|
|**client\_message\_id**|uuid|Caller key|
|**message\_id**|uuid|Canonical message|
|**result\_seq**|bigint|Returned seq|
|**request\_hash**|bytea|Detect mismatched retries|
|**expires\_at**|timestamptz|Dedup window|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: messages 1:1 logical

Indexes (candidate DDL): UNIQUE(channel\_id,author\_user\_id,client\_message\_id); INDEX(expires\_at)

Invariants / constraints: TTL >= documented retry window; retain while potential retry

Access patterns: lookup duplicate send
### **5. threads**
Thread management with root channel

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**community\_id**|uuid|Tenant|
|**channel\_id**|uuid|Channel|
|**root\_message\_id**|uuid|Root message|
|**created\_by\_user\_id**|uuid|Owner|
|**name**|varchar(160)|Optional topic|
|**state**|thread\_state|Open/Locked/Archived|
|**reply\_count**|bigint|Projection|
|**last\_reply\_seq**|bigint|Last local seq|
|**archived\_at**|timestamptz|Archive|
|**locked\_at**|timestamptz|Locked|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: 1 root message : 0..1 thread

Indexes (candidate DDL): UNIQUE(root\_message\_id); INDEX(channel\_id,state,updated\_at DESC)

Invariants / constraints: Parent/root ACL inherited

Access patterns: list threads in channel

**3. BẢNG threads — QUẢN LÝ LUỒNG THẢO LUẬN CON**

Khi một kênh có quá nhiều người chat, nếu mọi người cùng bàn luận sâu về một vấn đề sẽ làm trôi mất các thông tin khác. GLITCH cho phép tạo một **Thread (Luồng thảo luận con)** neo trực tiếp vào một tin nhắn gốc (root\_message\_id). 

[ Kênh chính: #backend-dev ]

`  `├── Tin nhắn #101: "Hệ thống đang bị nghẽn DB!" (root\_message\_id)

`  `│     └── 🧵 [ THREAD: "Điều tra lỗi DB Pool" ] (Bảng messaging.threads)

`  `│            ├── Tin trả lời A (lưu trong bảng messages với thread\_root\_message\_id = #101)

`  `│            └── Tin trả lời B (lưu trong bảng messages với thread\_root\_message\_id = #101)

`  `└── Tin nhắn #102: "Trưa nay ăn gì anh em?"

- **Các thuộc tính cốt lõi:**
  - root\_message\_id: Tin nhắn khởi đầu của luồng thảo luận. 
  - state: Trạng thái luồng (OPEN - đang mở, LOCKED - khóa chỉ cho đọc không cho trả lời thêm, ARCHIVED - đóng lưu trữ khi lâu không có tương tác) — thực thi **FR-018**. 
  - reply\_count & last\_reply\_seq: Các con số tính sẵn (Projection) để giao diện hiển thị ngay *"Có 15 câu trả lời • Vừa xong"* dưới chân tin nhắn gốc mà không cần chạy lệnh COUNT(\*) tốn kém. 
- **Bất biến bảo mật (ACL Inheritance):**
  - Thread không có bảng phân quyền riêng; nó **kế thừa 100% quyền truy cập từ kênh cha (channel\_id) và tin nhắn gốc (root\_message\_id)**. Nếu tin nhắn gốc bị xóa hoặc người dùng mất quyền vào kênh cha, họ lập tức bị chặn không thể xem hay trả lời vào Thread (**FR-018, FR-027**). 
- **Thiết kế Index:**
  - UNIQUE(root\_message\_id): Đảm bảo mỗi tin nhắn gốc chỉ có thể mở tối đa **1 luồng Thread duy nhất** (Quan hệ 1 : 0..1). 
  - INDEX(channel\_id, state, updated\_at DESC): Phục vụ tính năng bấm vào nút *"Danh sách các Thread đang hoạt động trong kênh"* sắp xếp theo luồng nào vừa có tin nhắn mới nhất nổi lên đầu. 

### **6. message\_reactions**
Idempotent actor-emoji relationship

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**message\_id**|uuid FK|Message|
|**user\_id**|uuid|Reactor logical|
|**emoji\_key**|varchar(100)|Normalized emoji/custom ref|
|**active**|boolean|Active flag|
|**reacted\_at**|timestamptz|Event|
|**removed\_at**|timestamptz|Tombstone|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: message N:M user reaction

Indexes (candidate DDL): UNIQUE(message\_id,user\_id,emoji\_key); INDEX(message\_id,emoji\_key) WHERE active

Invariants / constraints: Single upsert per reaction

Access patterns: react/unreact; count aggregate

**4. BẢNG message\_reactions & message\_reaction\_counts — CƠ CHẾ CQRS CHO BIỂU TƯỢNG CẢM XÚC**

Tại sao chỉ một tính năng thả tim / thả ha-ha (Reactions) mà GLITCH lại phải tách thành **2 bảng riêng biệt**? Đây là ứng dụng điển hình của mẫu thiết kế tách biệt Đọc và Ghi (**CQRS / Read Projection**) để chịu tải 50K RPS: 

+---------------------------------------+       +---------------------------------------+

|      messaging.message\_reactions      |       |   messaging.message\_reaction\_counts   |

|         (BẢNG GHI CHI TIẾT)           |       |      (BẢNG ĐỌC TỔNG HỢP SIÊU TỐC)     |

+---------------------------------------+       +---------------------------------------+

| • message\_id (FK)                     |       | • message\_id (FK)                     |

| • user\_id (Ai thả?)                   | ----> | • emoji\_key (Biểu tượng gì: "👍", "❤️")|

| • emoji\_key ("👍", ":custom\_cat:")    | Đồng  | • count (bigint - Tổng số lượt: 1420) |

| • active (boolean: true=bật, false=gỡ)| bộ    | • projection\_version (Watermark)      |

| • reacted\_at / removed\_at (Tombstone) |       |                                       |

+---------------------------------------+       +---------------------------------------+

| UNIQUE(message\_id, user\_id, emoji\_key)|       | UNIQUE(message\_id, emoji\_key)         |

| INDEX(message\_id, emoji\_key)          |       |                                       |

|   WHERE active = true                 |       |                                       |

+---------------------------------------+       +---------------------------------------+

**1. Bảng message\_reactions (Lưu vết từng cá nhân - Idempotent Write)**

- **Chống tăng khống số lượng (FR-029):** Nhờ chỉ mục UNIQUE(message\_id, user\_id, emoji\_key), một người dùng dù có bấm liên tục 100 lần vào biểu tượng ❤️ trên cùng một tin nhắn thì trong DB cũng chỉ có đúng **1 dòng duy nhất**. 
- **Tại sao lại dùng cờ active (boolean) và removed\_at thay vì xóa dòng (DELETE)?**
  - Người dùng mạng xã hội có thói quen bấm thả tim rồi lại bấm gỡ ra liên tục (Toggle reaction). 
  - Trong PostgreSQL, nếu dùng lệnh DELETE rồi lại INSERT, đĩa cứng sẽ sinh ra rất nhiều bản ghi chết (Dead Tuples), gây phình bảng và tốn tài nguyên VACUUM. 
  - Giải pháp của GLITCH: Chỉ dùng một lệnh **Upsert (INSERT ... ON CONFLICT DO UPDATE)** để bật/tắt cờ active = true / false. 
  - Kèm theo đó là một **Partial Index**: INDEX(message\_id, emoji\_key) WHERE active — chỉ lập chỉ mục cho những lượt thả reaction đang còn bật, bỏ qua những người đã gỡ. 

### **7. message\_reaction\_counts**
Derived counts for fast reads

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**message\_id**|uuid FK|Message|
|**emoji\_key**|varchar(100)|Emoji|
|**count**|bigint|Nonnegative|
|**projection\_version**|bigint|Event watermark|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: message 1:N

Indexes (candidate DDL): UNIQUE(message\_id,emoji\_key)

Invariants / constraints: Atomic guarded + reconciliation

Access patterns: render message reactions

**2. Bảng message\_reaction\_counts (Bản chiếu đếm sẵn - Fast Read)**

- **Bài toán hiệu năng:** Khi một người mở kênh chat và tải 50 tin nhắn lên màn hình, nếu mỗi tin nhắn có 1.000 người thả reaction, và DB phải chạy lệnh SELECT emoji\_key, COUNT(\*) FROM message\_reactions GROUP BY emoji\_key trên 50.000 dòng chi tiết, CPU của Database sẽ sập ngay lập tức ở mức tải 50K RPS! 
- **Giải pháp:** Bảng message\_reaction\_counts lưu sẵn con số tổng hợp (count) cho từng loại emoji trên từng tin nhắn. 
  - Khi hiển thị tin nhắn, hệ thống chỉ đọc bảng tổng hợp này (mỗi loại emoji chỉ tốn đúng 1 dòng). 
  - Khi có người bấm thả/gỡ ở bảng chi tiết, bộ đếm count được cập nhật nguyên tử (atomic +1 hoặc -1 kèm ràng buộc không âm count >= 0) và được đối soát định kỳ qua projection\_version.

### **8. message\_mentions**
Resolved mention references immutable IDs

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**message\_id**|uuid FK|Message|
|**mentioned\_user\_id**|uuid|Logical identity ref|
|**mention\_type**|mention\_type|User/Role/Everyone|
|**mentioned\_role\_id**|uuid|Logical access ref|
|**notified\_at**|timestamptz|Notification progress|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: messages 1:N

Indexes (candidate DDL): UNIQUE(message\_id,mention\_type,mentioned\_user\_id,mentioned\_role\_id) NULLS NOT DISTINCT

Invariants / constraints: Mention ACL at delivery time

Access patterns: mention notification jobs

Khi bạn gõ @KhaiNguyen hoặc @Moderator hay @everyone trong tin nhắn, hệ thống bóc tách các lượt nhắc tên này lưu vào bảng message\_mentions. 

+-----------------------------------------------------------------------------------+

|                        BẢNG messaging.message\_mentions                            |

+-----------------------------------------------------------------------------------+

|  id (PK)                  | UUIDv7 định danh lượt mention                         |

|  message\_id (FK)          | Thuộc tin nhắn nào                                    |

|  mention\_type             | Enum: USER (Cá nhân) / ROLE (Chức danh) / EVERYONE    |

|  mentioned\_user\_id        | UUID người được tag (Nullable nếu tag Role/Everyone)  |

|  mentioned\_role\_id        | UUID Role được tag (Nullable nếu tag User/Everyone)   |

|  notified\_at              | timestamptz - Đánh dấu thời điểm đã đẩy thông báo     |

+-----------------------------------------------------------------------------------+

|  INDEX: UNIQUE(message\_id, mention\_type, mentioned\_user\_id, mentioned\_role\_id)    |

|         NULLS NOT DISTINCT                                                        |

+-----------------------------------------------------------------------------------+

- **Bất biến danh tính khi đổi tên (FR-002, FR-050):**
  - Giao diện không lưu chết chữ @KhaiNguyen dưới dạng văn bản thuần túy mà phân giải thành mentioned\_user\_id bất biến. Sau này dù bạn có đổi username thành @QuocKhai\_Dev, toàn bộ các tin nhắn cũ từ năm ngoái vẫn trỏ chính xác về tài khoản của bạn. 
- **Kỹ thuật PostgreSQL 15+ cực hay: NULLS NOT DISTINCT:**
  - Hãy nhìn vào 4 cột trong khóa Unique: (message\_id, mention\_type, mentioned\_user\_id, mentioned\_role\_id). 
  - Nếu bạn tag @everyone, cả 2 cột mentioned\_user\_id và mentioned\_role\_id đều mang giá trị NULL. 
  - **Luật mặc định của SQL chuẩn:** Hai giá trị NULL được coi là không bằng nhau (NULL != NULL). Do đó, nếu dùng UNIQUE thông thường, một tin nhắn có thể chèn 10 dòng (msg\_1, 'EVERYONE', NULL, NULL) trùng lặp mà PostgreSQL không hề chặn! 
  - **Giải pháp của GLITCH:** Gắn từ khóa **NULLS NOT DISTINCT** (tính năng của PostgreSQL 15 trở lên) vào chỉ mục UNIQUE. Nó ép PostgreSQL coi hai giá trị NULL ở cùng vị trí là giống hệt nhau, đảm bảo trong 1 tin nhắn mỗi người, mỗi Role hoặc @everyone chỉ được ghi nhận đúng **1 lần duy nhất**, không bao giờ gửi lặp thông báo ping người nhận. 

### **9. message\_attachments**
Message to approved uploaded object

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**message\_id**|uuid FK|Parent|
|**asset\_id**|uuid|Logical asset record|
|**position**|smallint|Order|
|**filename\_snapshot**|text|Presentation|
|**mime\_snapshot**|text|Content type|
|**scan\_state**|scan\_state|Pending/Clean/Quarantined|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: messages 1:N

Indexes (candidate DDL): UNIQUE(message\_id,asset\_id); INDEX(asset\_id)

Invariants / constraints: No raw unsigned object access

Access patterns: resolve attachments of message

**6. BẢNG uploaded\_assets & message\_attachments — QUẢN LÝ TỆP ĐÍNH KÈM VÀ QUÉT MÃ ĐỘC**

Tại sao GLITCH không gộp chung thông tin file vào một bảng duy nhất mà lại tách thành **uploaded\_assets (Quản lý vật lý tệp trên kho lưu trữ)** và **message\_attachments (Liên kết tệp vào tin nhắn)**? 

Bởi vì **vòng đời của việc tải file lên (Upload Lifecycle) diễn ra TRƯỚC và ĐỘC LẬP với vòng đời gửi tin nhắn (Message Lifecycle)**! 

[ Bước 1: Xin quyền tải file (FR-047) ]

Client ──(POST /v1/uploads/authorize)──> Go API tạo dòng trong [ uploaded\_assets ]:

`                                         `• upload\_state = 'INITIATED'

`                                         `• scan\_state   = 'PENDING'

`                                         `• Trả về Presigned URL (S3/MinIO) ngắn hạn

[ Bước 2: Tải thẳng lên S3 & Quét Virus (FR-048) ]

Client ──(PUT file trực tiếp)──────────> [ MinIO / Amazon S3 ] (Không đi qua Go API!)

`                                                `│

`                                                `▼

`                                         `[ Antivirus Worker ] quét MIME, kích thước, mã độc:

`                                         `• Nếu an toàn -> Cập nhật [ uploaded\_assets ]:

`                                           `upload\_state = 'FINALIZED', scan\_state = 'CLEAN'

`                                         `• Nếu có virus -> scan\_state = 'QUARANTINED' (Cách ly!)

[ Bước 3: Bấm nút Gửi tin nhắn kèm File (FR-049) ]

Client ──(POST /messages kèm asset\_id)─> Go API tạo dòng trong [ messages ] 

`                                         `VÀ nối vào bảng [ message\_attachments ][cite: 2, 3]

**1. Bảng uploaded\_assets (Quản trị Vật lý & An toàn Tệp)**

- **Các thuộc tính bảo mật cốt lõi:**
  - storage\_bucket & object\_key: Đường dẫn lưu trữ thực tế trên MinIO/S3 (do server tự sinh ngẫu nhiên, không bao giờ dùng tên file gốc của người dùng đặt làm đường dẫn lưu trữ để chống tấn công đoán URL - **FR-047**). 
  - sha256 (bytea): Mã băm nội dung file phục vụ kiểm tra toàn vẹn và đối chiếu danh sách đen các file mã độc đã biết. 
  - original\_filename & content\_type: Tên file gốc (được coi là dữ liệu không đáng tin cậy - *untrusted display*) và định dạng MIME thực tế do server tự đọc byte đầu của file để xác minh (*trusted sniff*) nhằm chống trò giả mạo đuôi file virus.exe thành anh\_dep.jpg. 
  - upload\_state (INITIATED → UPLOADED → FINALIZED / ABORTED) & scan\_state (PENDING → CLEAN / QUARANTINED / FAILED). 
- **Tại sao tách riêng lại giúp dọn rác dễ dàng (Kịch bản lỗi F-020)?**
  - Người dùng rất hay chọn đính kèm 1 tấm ảnh vào khung chat (file đã tải lên S3 xong), nhưng sau đó lại đổi ý xóa đi không bấm gửi tin nhắn nữa[cite: 2].
  - Nhờ bảng uploaded\_assets và chỉ mục INDEX(scan\_state, created\_at), một tiến trình nền sẽ dễ dàng tìm ra các file mồ côi (đã tải lên quá 24 giờ nhưng không được gắn vào bất kỳ tin nhắn nào trong message\_attachments) hoặc các file bị lỗi giữa chừng (ABORTED) để xóa khỏi S3, tiết kiệm chi phí lưu trữ đám mây. 

**2. Bảng message\_attachments (Bảng nối Tin nhắn và Tệp)**

- **Vai trò:** Khi người dùng thực sự bấm gửi tin nhắn, hệ thống chèn bản ghi vào đây để gắn kết message\_id với asset\_id theo thứ tự hiển thị (position smallint)[cite: 2, 3].
- **Lưu bản chụp (filename\_snapshot, mime\_snapshot, scan\_state):**
  - Bảng này lưu sẵn tên file, kiểu MIME và trạng thái quét virus ngay tại đây (Denormalization có chủ đích). 
  - Khi người dùng cuộn đọc lịch sử chat, giao diện có đủ thông tin để vẽ khung hiển thị file đính kèm ngay lập tức mà không cần JOIN sang bảng uploaded\_assets nặng nề. 
- **Quy tắc bất biến khi tải xuống (FR-048, Kịch bản lỗi F-021):**
  - Không bao giờ công khai đường dẫn S3 ra ngoài internet. 
  - Khi người nhận bấm vào tải file, server kiểm tra quyền đọc kênh của người đó **VÀ** kiểm tra scan\_state == 'CLEAN'[cite: 2, 3]. Nếu file đang PENDING (chưa quét xong) hoặc QUARANTINED (nhiễm mã độc), hệ thống chặn đứng việc cấp link tải xuống[cite: 2, 3].

### **10. uploaded\_assets**
Object-storage metadata/AV lifecycle

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**owner\_user\_id**|uuid|Owner|
|**community\_id**|uuid|Tenant|
|**object\_key**|text|S3/MinIO key|
|**storage\_bucket**|text|Logical bucket|
|**sha256**|bytea|Content hash|
|**original\_filename**|text|Untrusted display|
|**content\_type**|text|Trusted sniff|
|**size\_bytes**|bigint|Exact bytes|
|**width\_px**|integer|Optional|
|**height\_px**|integer|Optional|
|**scan\_state**|scan\_state|Pending/Clean/Quarantined|
|**upload\_state**|upload\_state|Initiated/Uploaded/Finalized|
|**storage\_class**|text|Storage|
|**retention\_until**|timestamptz|Policy|
|**deleted\_at**|timestamptz|Tombstone|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: assets 1:N links

Indexes (candidate DDL): UNIQUE(storage\_bucket,object\_key); INDEX(owner\_user\_id,created\_at DESC); INDEX(scan\_state,created\_at)

Invariants / constraints: Presigned uploads + virus scanner + finalized gate

Access patterns: fetch object metadata; cleanup
### **11. message\_pins**
Channel pinned messages

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**channel\_id**|uuid|Target|
|**message\_id**|uuid FK|Message|
|**pinned\_by\_user\_id**|uuid|Actor|
|**pinned\_at**|timestamptz|Pin|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: channel N:M messages

Indexes (candidate DDL): UNIQUE(channel\_id,message\_id); INDEX(channel\_id,pinned\_at DESC)

Invariants / constraints: Moderation removal updates pin

Access patterns: list pinned

**1. Tại sao tách bảng message\_pins riêng dù trong bảng messages đã có cột pinned\_at?**

- Trong bảng messages, cột pinned\_at chỉ đóng vai trò là một **cờ hiển thị nhanh (Projection Flag)** để khi người dùng đang cuộn đọc khung chat chính, giao diện biết tin nhắn đó có biểu tượng cái ghim nhỏ ở góc hay không. 
- Khi người dùng bấm vào nút *"Xem danh sách tin nhắn đã ghim"* của một kênh có 5 triệu tin nhắn, nếu không có bảng message\_pins riêng, Database sẽ phải quét hoặc duy trì index trên bảng messages khổng lồ. 
- Tách ra bảng message\_pins giúp gom riêng các tin được ghim (thường mỗi kênh chỉ giới hạn 50–100 tin ghim) vào một bảng siêu nhỏ, lưu trữ thêm thông tin kiểm toán pinned\_by\_user\_id (ai là người ghim). 

**2. Bất biến nghiệp vụ & Hoạt động của Index**

- **Bất biến kiểm duyệt (Invariant: *"Moderation removal updates pin"*):** Nếu một tin nhắn đang được ghim mà sau đó bị người dùng xóa hoặc bị AI/Moderator ẩn đi do vi phạm tiêu chuẩn cộng đồng (**FR-026, FR-033**), hệ thống bắt buộc phải gỡ bỏ bản ghi tương ứng trong message\_pins để tin nhắn vi phạm không còn nằm trên bảng ghim của kênh. 
- **Hoạt động của Index:**
  - UNIQUE(channel\_id, message\_id): Đảm bảo một tin nhắn không bao giờ bị ghim trùng 2 lần trong cùng một kênh. 
  - INDEX(channel\_id, pinned\_at DESC): Khi mở danh sách ghim, PostgreSQL nhảy thẳng vào nhánh channel\_id và đọc từ trên xuống dưới theo thứ tự tin nào mới ghim nhất hiện lên đầu mà không tốn CPU sắp xếp. 

### **12. read\_cursors**
Coalesced read position, not each delivery

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**user\_id**|uuid|Member|
|**channel\_id**|uuid|Channel|
|**last\_read\_seq**|bigint|Monotonic cursor|
|**last\_delivered\_seq**|bigint|Advisory|
|**read\_at**|timestamptz|Read|
|**device\_sync\_version**|bigint|Merge|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: user N:M channels

Indexes (candidate DDL): UNIQUE(user\_id,channel\_id); INDEX(channel\_id,last\_read\_seq)

Invariants / constraints: Upsert GREATEST; avoid every-message write

Access patterns: unread counts/reconnect

**2. BẢNG read\_cursors — CON TRỎ ĐỌC GOM NHÓM (TRÁNH THẢM HỌA GHI DB)**

Đây là một trong những thiết kế quan trọng nhất để bảo vệ Database không bị sập dưới tải cao (**Chương 5.4 File 01** & **FR-052 File 02**). 

+-----------------------------------------------------------------------------------+

|                            BẢNG messaging.read\_cursors                            |

+-----------------------------------------------------------------------------------+

|  id (PK)                  | UUIDv7 định danh bản ghi con trỏ                      |

|  user\_id                  | UUID của thành viên                                   |

|  channel\_id               | UUID của kênh chat                                    |

|  last\_read\_seq            | bigint - Số thứ tự tin nhắn cao nhất đã đọc           |

|  last\_delivered\_seq       | bigint - Số thứ tự tin nhắn đã chuyển tới máy (tư vấn)|

|  read\_at                  | timestamptz - Thời điểm cập nhật trạng thái đọc       |

|  device\_sync\_version      | bigint - Phiên bản đồng bộ giữa nhiều thiết bị        |

|  version                  | bigint - Khóa lạc quan (Optimistic Locking)           |

+-----------------------------------------------------------------------------------+

|  INDEXES:                 | 1. UNIQUE(user\_id, channel\_id)                        |

|                           | 2. INDEX(channel\_id, last\_read\_seq)                   |

+-----------------------------------------------------------------------------------+

**1. Bài toán thảm họa nếu thiết kế ngây thơ ("Per-Message Read Receipt")**

Hãy tưởng tượng một kênh thông báo có **1.000 người đang online**. 

- Khi có 1 tin nhắn mới gửi vào, nếu hệ thống thiết kế bảng message\_reads(message\_id, user\_id) để lưu trạng thái từng người đã đọc từng tin: **1 tin nhắn gửi đi sẽ kéo theo 1.000 lệnh INSERT đồng thời vào Database**! 
- Nếu có 100 tin nhắn/giây → Database phải gánh **100.000 lệnh INSERT/giây** chỉ để đánh dấu chữ *"Đã xem"*. Hệ thống PostgreSQL sẽ cạn kiệt IOPS và sập ngay lập tức! 

**2. Giải pháp "Coalesced Read Position" của GLITCH**

Nhờ hệ thống đã có số thứ tự liên tục channel\_seq (1, 2, 3...), GLITCH không cần lưu bạn đã đọc những tin nhắn nào. Hệ thống chỉ cần lưu **duy nhất 1 dòng cho mỗi cặp (user\_id, channel\_id)** chứa con số last\_read\_seq: 

Kênh #backend đang ở tin nhắn mới nhất: channel\_seq = 500

Bảng read\_cursors của User Khải lưu:   last\_read\_seq = 480

==> Suy ra ngay lập tức:

`    `• Các tin từ 1 đến 480: Khải ĐÃ ĐỌC.

`    `• Các tin từ 481 đến 500: Khải CHƯA ĐỌC (Số tin chưa đọc = 500 - 480 = 20 tin!)

Khi bạn mở kênh #backend ra và cuộn xuống đáy (đọc hết một lúc 20 tin nhắn từ 481 đến 500), thay vì ghi 20 dòng vào DB, ứng dụng chỉ gửi 1 lệnh cập nhật gộp (Coalesced Update) đẩy last\_read\_seq nhảy vọt từ 480 lên 500! 

**3. Kỹ thuật Upsert GREATEST — Chống nhảy lùi con trỏ đa thiết bị**

Giả sử bạn vừa mở GLITCH trên Laptop (đã đọc đến tin số **500**), trong khi chiếc Điện thoại của bạn mạng chậm lúc đó mới gửi gói tin báo đã đọc đến tin số **490** lên server. 

- Nếu dùng lệnh UPDATE last\_read\_seq = 490 bình thường, con trỏ đọc của bạn sẽ bị **tụt lùi từ 500 về 490**, làm 10 tin nhắn đã đọc trên laptop tự nhiên sáng đèn báo "Chưa đọc" trở lại! 
- **Bất biến của GLITCH:** Con trỏ last\_read\_seq là **đơn điệu tăng (Monotonic cursor)** — chỉ có tiến lên chứ không bao giờ lùi lại. Câu lệnh SQL thực thi dưới PostgreSQL sử dụng hàm GREATEST: 

SQL

INSERT INTO messaging.read\_cursors (id, user\_id, channel\_id, last\_read\_seq, read\_at)

VALUES ($1, $2, $3, $4, NOW())

ON CONFLICT (user\_id, channel\_id) 

DO UPDATE SET 

`    `last\_read\_seq = GREATEST(messaging.read\_cursors.last\_read\_seq, EXCLUDED.last\_read\_seq),

`    `read\_at = NOW(),

`    `device\_sync\_version = messaging.read\_cursors.device\_sync\_version + 1

WHERE EXCLUDED.last\_read\_seq > messaging.read\_cursors.last\_read\_seq;

- Mệnh đề WHERE EXCLUDED.last\_read\_seq > ... giúp PostgreSQL **bỏ qua luôn thao tác ghi đĩa (No-Op)** nếu con số gửi lên nhỏ hơn hoặc bằng số hiện tại, tiết kiệm tối đa tài nguyên WAL và tránh làm phình bảng. 

**4. Hoạt động của Index**

- UNIQUE(user\_id, channel\_id): Đảm bảo mỗi thành viên trong 1 kênh chỉ tốn đúng 1 dòng dữ liệu duy nhất suốt đời, đồng thời giúp truy vấn lấy trạng thái chưa đọc của toàn bộ các kênh khi người dùng vừa mở app đạt tốc độ tối đa. 
- INDEX(channel\_id, last\_read\_seq): Giúp kênh kiểm tra nhanh những thành viên nào đã đọc đến mốc tin nhắn nhất định. 

Không, hệ thống tuyệt đối không gửi 1 lệnh UPDATE cho mỗi 1 tin nhắn được đọc. Tài liệu thiết kế của GLITCH quy định rõ bất biến cho bảng read\_cursors là: "Coalesced read position, not each delivery" và "avoid every-message write" (Vị trí đọc gom nhóm, tránh ghi DB trên từng tin nhắn).   Dưới đây là giải thích chi tiết về cách hệ thống gom nhóm việc đọc ngoài thực tế và mổ xẻ từng dòng của câu lệnh SQL trên.PHẦN 1: TẠI SAO KHÔNG GỬI LỆNH UPDATE CHO TỪNG TIN NHẮN? (CƠ CHẾ DEBOUNCE & COALESCING)Nếu một kênh chat sôi động có 20 tin nhắn mới mỗi giây và bạn đang mở màn hình nhìn vào đó, việc bắn 20 request cập nhật read\_cursors mỗi giây lên server sẽ biến thành một cuộc tấn công DDoS tự sát vào chính Database của mình.   Thay vào đó, GLITCH sử dụng kỹ thuật Gom nhóm tại Client (Client-side Debouncing / Throttling) kết hợp Coalescing tại Server:   [ Màn hình của bạn đang mở kênh #general ]

`  `│

`  `├── Giây thứ 1: Nhận tin seq = 481 (Client ghi nhớ tạm trong RAM: "đang thấy 481")

`  `├── Giây thứ 2: Cuộn chuột qua tin 482, 483, 485, 490 (Client cập nhật biến tạm: "đang thấy 490")

`  `├── Giây thứ 3: Cuộn tiếp xuống đáy, thấy tin số 500 (Client cập nhật biến tạm: "đang thấy 500")

`  `│

`  `▼ (Sau mỗi 3–5 giây nghỉ tay, hoặc khi bạn chuyển sang kênh khác / đóng tab)

[ Client chỉ bắn ĐÚNG 1 REQUEST DUY NHẤT lên Server ]

`  `└── Payload: { "channel\_id": "#general", "last\_read\_seq": 500 }

Kết quả: Bạn vừa đọc lướt qua 20 tin nhắn (từ 481 đến 500), nhưng toàn bộ hệ thống từ Frontend $\rightarrow$ Backend Go $\rightarrow$ PostgreSQL chỉ phải thực hiện đúng 1 lần ghi duy nhất với con số cuối cùng là 500.   Vì channel\_seq là số thứ tự liên tục tăng dần, khi biết bạn đã đọc đến số 500, hệ thống mặc định hiểu toàn bộ các tin từ 1 đến 500 đều đã được đọc.   PHẦN 2: GIẢI PHẪU CHI TIẾT CÂU LỆNH SQL UPSERTCâu lệnh SQL này trong PostgreSQL được gọi là UPSERT (INSERT kết hợp UPDATE nếu bị trùng khóa). Trong PostgreSQL, từ khóa EXCLUDED là một bảng ảo đặc biệt đại diện cho "dữ liệu mới mà bạn vừa cố gắng INSERT vào nhưng bị đụng độ".   Hãy lấy ví dụ cụ thể:Dữ liệu hiện tại đang nằm trong DB (do Laptop vừa báo lên): last\_read\_seq = 500.   Dữ liệu mới gửi tới (do chiếc Điện thoại mạng lag gửi trễ): muốn lưu last\_read\_seq = 490.   Cùng đọc từng phần của câu lệnh SQL khi gói tin 490 của Điện thoại chạm vào Database:Bước 1: Thử chèn dòng mới (INSERT)SQLINSERT INTO messaging.read\_cursors (id, user\_id, channel\_id, last\_read\_seq, read\_at)

VALUES ($1, 'user\_khai', 'channel\_A', 490, NOW())

Ban đầu, khi bạn mới tham gia kênh và đọc tin nhắn lần đầu tiên trong đời, bảng read\_cursors chưa có dòng nào của bạn ở kênh này. Câu lệnh INSERT sẽ chạy thành công ngay lập tức.   Bước 2: Phát hiện đụng độ khóa (ON CONFLICT)SQLON CONFLICT (user\_id, channel\_id)

Vì bảng này có chỉ mục UNIQUE(user\_id, channel\_id) (mỗi người trong 1 kênh chỉ có tối đa 1 dòng con trỏ đọc), nên từ lần đọc thứ 2 trở đi, lệnh INSERT sẽ đụng độ với dòng cũ đang có trong DB (user\_khai, channel\_A).   Thay vì báo lỗi đỏ và dừng lại, cụm ON CONFLICT bảo PostgreSQL: "Nếu thấy có dòng của user\_khai ở channel\_A rồi, hãy chuyển sang chạy lệnh DO UPDATE bên dưới".   Bước 3: Gán giá trị mới với EXCLUDED và GREATESTSQLDO UPDATE SET 

`    `last\_read\_seq = GREATEST(messaging.read\_cursors.last\_read\_seq, EXCLUDED.last\_read\_seq),

`    `read\_at = NOW(),

`    `device\_sync\_version = messaging.read\_cursors.device\_sync\_version + 1

Ở đây có 2 đại lượng:messaging.read\_cursors.last\_read\_seq: Giá trị CŨ đang nằm trong bảng trên ổ cứng (đang là 500).   EXCLUDED.last\_read\_seq: Giá trị MỚI nằm trong câu lệnh INSERT bị từ chối ở Bước 1 (đang là 490).   Hàm GREATEST(500, 490) sẽ lấy số lớn hơn giữa hai số $\rightarrow$ Trả về 500. Điều này đảm bảo con trỏ không bao giờ bị tụt lùi.   Bước 4: Chốt chặn tối ưu hóa phần cứng (WHERE EXCLUDED...)SQLWHERE EXCLUDED.last\_read\_seq > messaging.read\_cursors.last\_read\_seq;

Đây là dòng tinh tế nhất của câu lệnh. Bạn có thể thắc mắc: "Đã có hàm GREATEST giữ lại số 500 rồi, tại sao còn phải thêm dòng WHERE 490 > 500 ở cuối làm gì nữa?"Bản chất vật lý của PostgreSQL (MVCC):Nếu không có dòng WHERE này, khi 490 gửi vào, hàm GREATEST(500, 490) vẫn tính ra 500, nhưng PostgreSQL vẫn thực hiện lệnh UPDATE ghi đè một dòng mới có giá trị 500 xuống ổ cứng, đánh dấu dòng 500 cũ là "Dead Tuple" (rác), ghi thêm nhật ký vào WAL và cập nhật lại read\_at = NOW()!   Khi có dòng WHERE EXCLUDED.last\_read\_seq > messaging.read\_cursors.last\_read\_seq (tức là kiểm tra 490 > 500 $\rightarrow$ SAI / FALSE): PostgreSQL sẽ hủy bỏ hoàn toàn thao tác UPDATE ngay lập tức (No-Op)! Không có một byte nào bị ghi xuống đĩa cứng, không sinh ra bản ghi rác, không tốn I/O.   
### **13. message\_retention\_jobs**
Batch tombstone purge ledger

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**community\_id**|uuid|Tenant|
|**channel\_id**|uuid|Channel|
|**cursor\_seq**|bigint|Progress|
|**cutoff\_at**|timestamptz|TTL bound|
|**state**|job\_state|Pending/Running/Failed/Done|
|**attempts**|integer|Retries|
|**last\_error\_code**|text|Diagnosis|
|**started\_at**|timestamptz|Start|
|**completed\_at**|timestamptz|Done|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: channel logical 1:N

Indexes (candidate DDL): INDEX(state,created\_at) WHERE state IN (PENDING,FAILED)

Invariants / constraints: Purge search/embedding asynchronously

Access patterns: sweep expired content

**3. BẢNG message\_retention\_jobs — SỔ CÁI TỰ ĐỘNG DỌN DẸP TIN HẾT HẠN**

Theo yêu cầu **FR-028**, mỗi cộng đồng hoặc kênh chat (tùy theo gói cước Free hay Pro) có thể quy định thời hạn lưu trữ tin nhắn (ví dụ: tự động xóa các tin nhắn cũ hơn 30 ngày hoặc 90 ngày)[cite: 2, 3].

+-----------------------------------------------------------------------------------+

|                      BẢNG messaging.message\_retention\_jobs                        |

+-----------------------------------------------------------------------------------+

|  id (PK)                  | UUIDv7 định danh tiến trình dọn dẹp                   |

|  community\_id             | UUID của Server (Tenant)                              |

|  channel\_id               | UUID của Kênh cần dọn dẹp                             |

|  cursor\_seq               | bigint - Con trỏ tiến độ (đã quét xóa đến seq nào)    |

|  cutoff\_at                | timestamptz - Mốc thời gian cắt (cũ hơn mốc này là xóa)|

|  state                    | Enum: PENDING / RUNNING / FAILED / DONE               |

|  attempts                 | integer - Số lần thử lại nếu gặp lỗi                  |

|  last\_error\_code          | text - Mã lỗi chẩn đoán nếu thất bại                  |

|  started\_at / completed\_at| timestamptz - Thời điểm bắt đầu và hoàn tất           |

+-----------------------------------------------------------------------------------+

|  INDEX: INDEX(state, created\_at) WHERE state IN ('PENDING', 'FAILED')             |

+-----------------------------------------------------------------------------------+

**1. Tại sao không chạy một câu DELETE FROM messages WHERE created\_at < NOW() - INTERVAL '30 days'?**

Nếu một kênh có 2 triệu tin nhắn hết hạn, việc chạy một câu lệnh DELETE hoặc UPDATE khổng lồ trên 2 triệu dòng cùng lúc sẽ gây ra thảm họa trên PostgreSQL: 

1. **Khóa bảng kéo dài (Long-held Locks):** Làm treo toàn bộ các tin nhắn mới đang được gửi vào kênh đó. 
1. **Tràn ngập nhật ký WAL (WAL Spike):** Làm nghẽn đường truyền đồng bộ sang các máy chủ Read Replica, gây trễ dữ liệu (Replication Lag) toàn hệ thống. 
1. **Mất đồng bộ với hệ thống bên ngoài:** Xóa trong DB xong nhưng chỉ mục trên Elasticsearch (ELK), Vector Embeddings của RAG và file đính kèm trên S3 vẫn còn nguyên (tạo ra **Ghost Search Results** - tìm kiếm vẫn ra tin nhắn đã hết hạn)! 

**2. Cách vận hành theo Lô có Con trỏ (Batch Tombstone Purge Ledger)**

Bảng message\_retention\_jobs biến việc dọn dẹp thành các tác vụ chia nhỏ có kiểm soát tiến độ qua cột **cursor\_seq**: 

[ Worker quét tìm Job ] (Dùng Partial Index: state IN ('PENDING', 'FAILED'))

`          `│

`          `▼

[ Bốc 1 lô nhỏ (ví dụ: 500 tin nhắn) có channel\_seq > cursor\_seq VÀ expires\_at <= cutoff\_at ]

`          `│

`          `├── 1. Chuyển status tin nhắn thành 'DELETED' (Tombstone), delete\_reason = 'RETENTION'

`          `├── 2. Phát sự kiện qua Outbox để:

`          `│       • Elasticsearch xóa văn bản khỏi chỉ mục tìm kiếm[cite: 2, 3]

`          `│       • Vector Store xóa chunk embedding của RAG[cite: 2, 3]

`          `│       • S3/MinIO lên lịch xóa các tệp đính kèm liên quan[cite: 2, 3]

`          `└── 3. Cập nhật tiến độ: SET cursor\_seq = :seq\_cuoi\_cung\_cua\_lo

`          `│

`          `▼

[ Lặp lại lô tiếp theo cho đến khi hết tin quá hạn -> Chuyển state = 'DONE' ]

- **Ưu điểm của cursor\_seq:** Nếu đang xóa đến tin nhắn thứ 50.000 mà máy chủ worker bị cúp điện hoặc khởi động lại, lần chạy tiếp theo worker đọc cursor\_seq = 50000 và chạy tiếp từ 50.001, không phải quét lại từ đầu[cite: 3].
- **Tối ưu hóa Partial Index:**

SQL

CREATE INDEX idx\_retention\_jobs\_active 

ON messaging.message\_retention\_jobs (state, created\_at) 

WHERE state IN ('PENDING', 'FAILED');

[cite: 3]

Hàng triệu job đã chạy xong (state = 'DONE') trong suốt nhiều năm sẽ tự động bị loại khỏi cây B-Tree này[cite: 3]. Chỉ mục chỉ chứa vài chục job đang chờ chạy (PENDING) hoặc cần chạy lại (FAILED), giúp worker tìm việc trong thời gian gần như bằng 0[cite: 3].

## **04 Subscription & Entitlement**
12 entities. Field format: attribute / PostgreSQL type / ý nghĩa. Nullable phải được quyết định bởi state machine; các optional được diễn giải trong column description, không coi tất cả NOT NULL.
### **1. plans**
Commercial plan definition

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**code**|varchar(40)|Stable public code|
|**name**|varchar(100)|Display|
|**scope**|plan\_scope|User/Community|
|**tier\_rank**|integer|Entitlement level|
|**state**|plan\_state|Draft/Active/Retired|
|**billing\_period**|billing\_period|Monthly/Yearly|
|**price\_minor**|bigint|Nonnegative integer cents|
|**currency**|char(3)|ISO4217|
|**trial\_days**|integer|Optional|
|**effective\_from**|timestamptz|Validity|
|**effective\_to**|timestamptz|Sunset|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: plans 1:N versions/subscriptions

Indexes (candidate DDL): UNIQUE(code)

Invariants / constraints: Price not mutable for historical subscriptions

Access patterns: available plans
### **2. plan\_versions**
Immutable feature catalog snapshot

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**plan\_id**|uuid FK|Plan|
|**revision**|integer|Version|
|**valid\_from**|timestamptz|Activation|
|**valid\_to**|timestamptz|End|
|**features\_json**|jsonb|Presentation copy only|
|**checksum**|bytea|Integrity|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: plan 1:N

Indexes (candidate DDL): UNIQUE(plan\_id,revision)

Invariants / constraints: True entitlement values normalized below

Access patterns: read plan revision
### **3. plan\_entitlements**
Feature grants per plan revision

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**plan\_version\_id**|uuid FK|Revision|
|**feature\_key**|varchar(100)|Feature registry key|
|**is\_enabled**|boolean|Permission gate|
|**quota\_limit**|bigint|Optional limit|
|**quota\_period**|quota\_period|Day/Month/Concurrent|
|**dimension**|text|Unit messages/GB/tasks|
|**overage\_policy**|overage\_policy|Reject/Throttle/Bill|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: plan versions 1:N

Indexes (candidate DDL): UNIQUE(plan\_version\_id,feature\_key)

Invariants / constraints: CHECK quota\_limit >= 0

Access patterns: get plan entitlements
### **4. subscriptions**
Paid/trial subscription aggregate

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**subscriber\_type**|subscriber\_type|User/Community|
|**subscriber\_id**|uuid|Cross context logical ID|
|**plan\_version\_id**|uuid FK|Revision|
|**status**|subscription\_status|Trialing/Active/PastDue/Canceled/Expired|
|**started\_at**|timestamptz|Start|
|**current\_period\_start**|timestamptz|Period|
|**current\_period\_end**|timestamptz|Renewal|
|**cancel\_at\_period\_end**|boolean|Cancellation|
|**canceled\_at**|timestamptz|Cancellation time|
|**trial\_end**|timestamptz|Trial|
|**provider\_customer\_ref**|text|External provider token|
|**provider\_subscription\_ref**|text|External token|
|**billing\_epoch**|bigint|Version fencing|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: plan version 1:N

Indexes (candidate DDL): INDEX(subscriber\_type,subscriber\_id,status); UNIQUE(provider\_subscription\_ref) WHERE provider\_subscription\_ref IS NOT NULL

Invariants / constraints: No raw card details; versioned transitions

Access patterns: resolve active plan
### **5. subscription\_transitions**
Immutable billing state transitions

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**subscription\_id**|uuid FK|Aggregate|
|**from\_status**|subscription\_status|Prior|
|**to\_status**|subscription\_status|New|
|**effective\_at**|timestamptz|Transition|
|**cause**|transition\_cause|Renewal/Cancel/Payment|
|**event\_id**|uuid|Idempotency event|
|**actor\_user\_id**|uuid|Optional|
|**metadata**|jsonb|Redacted|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: subscription 1:N

Indexes (candidate DDL): UNIQUE(event\_id); INDEX(subscription\_id,effective\_at DESC)

Invariants / constraints: Compare expected epoch before status update

Access patterns: audit billing
### **6. entitlement\_snapshots**
Evaluated right with policy version

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**subscriber\_type**|subscriber\_type|Owner|
|**subscriber\_id**|uuid|Owner ID|
|**feature\_key**|varchar(100)|Feature|
|**allowed**|boolean|Allowed|
|**hard\_limit**|bigint|Quota|
|**effective\_from**|timestamptz|Start|
|**expires\_at**|timestamptz|TTL|
|**policy\_version**|bigint|Cache version|
|**source\_subscription\_id**|uuid FK|Subscription|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: subscription logical 1:N

Indexes (candidate DDL): UNIQUE(subscriber\_type,subscriber\_id,feature\_key); INDEX(expires\_at)

Invariants / constraints: May cache, but cannot blindly accept stale for paid writes

Access patterns: feature gate
### **7. usage\_periods**
Persistent counter period

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**subscriber\_type**|subscriber\_type|Owner|
|**subscriber\_id**|uuid|Owner|
|**feature\_key**|varchar(100)|Feature|
|**period\_start**|timestamptz|Bucket UTC|
|**period\_end**|timestamptz|End|
|**consumed**|bigint|Confirmed usage|
|**reserved**|bigint|In-flight usage|
|**hard\_limit**|bigint|Snapshot limit|
|**counter\_version**|bigint|Optimistic version|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: entitlement logical 1:N

Indexes (candidate DDL): UNIQUE(subscriber\_type,subscriber\_id,feature\_key,period\_start)

Invariants / constraints: CHECK consumed+reserved<=hard\_limit for hard quotas

Access patterns: atomic quota capacity
### **8. usage\_reservations**
Lease-based quota claims

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**usage\_period\_id**|uuid FK|Counter|
|**operation\_key**|uuid|Global idempotency|
|**units**|bigint|Reserved amount|
|**state**|reservation\_state|Reserved/Committed/Released/Expired|
|**leased\_until**|timestamptz|Recovery|
|**committed\_at**|timestamptz|Confirmed|
|**released\_at**|timestamptz|Compensated|
|**feature\_context**|jsonb|Bounded metadata|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: usage periods 1:N

Indexes (candidate DDL): UNIQUE(operation\_key); INDEX(state,leased\_until) WHERE state=RESERVED

Invariants / constraints: Commit/release idempotent and bounded

Access patterns: reconcile expired reservations
### **9. usage\_events**
Append-only metering records

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**event\_key**|uuid|Dedup|
|**subscriber\_type**|subscriber\_type|Owner|
|**subscriber\_id**|uuid|Owner|
|**feature\_key**|varchar(100)|Metric|
|**units**|bigint|Quantity|
|**occurred\_at**|timestamptz|Business time|
|**ingested\_at**|timestamptz|Consumer time|
|**source\_event\_id**|uuid|Upstream event|
|**origin\_service**|text|Producer|
|**period\_start**|timestamptz|Billing bucket|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: usage period 1:N logical

Indexes (candidate DDL): UNIQUE(event\_key); INDEX(subscriber\_id,feature\_key,occurred\_at DESC)

Invariants / constraints: No billing from untrusted client alone

Access patterns: billable usage tally
### **10. invoices**
Simulated invoice / provider-neutral record

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**subscriber\_type**|subscriber\_type|Owner|
|**subscriber\_id**|uuid|Owner|
|**subscription\_id**|uuid FK|Subscription|
|**invoice\_number**|varchar(50)|Unique|
|**status**|invoice\_status|Draft/Issued/Paid/Void|
|**period\_start**|timestamptz|Start|
|**period\_end**|timestamptz|End|
|**subtotal\_minor**|bigint|Pre-tax|
|**tax\_minor**|bigint|Tax|
|**total\_minor**|bigint|Sum|
|**currency**|char(3)|ISO|
|**issued\_at**|timestamptz|Issued|
|**due\_at**|timestamptz|Due|
|**paid\_at**|timestamptz|Paid|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: invoice 1:N lines

Indexes (candidate DDL): UNIQUE(invoice\_number); INDEX(subscriber\_id,issued\_at DESC)

Invariants / constraints: Immutable posted amounts

Access patterns: list invoices
### **11. invoice\_lines**
Charge details

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**invoice\_id**|uuid FK|Invoice|
|**feature\_key**|text|Charge code|
|**description**|text|Human friendly|
|**quantity**|numeric(20,6)|Usage|
|**unit\_price\_minor**|bigint|Per unit|
|**amount\_minor**|bigint|Extended|
|**source\_usage\_key**|text|Dedup key|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: invoice 1:N

Indexes (candidate DDL): UNIQUE(invoice\_id,source\_usage\_key)

Invariants / constraints: Atomic invoice building

Access patterns: invoice view
### **12. payment\_simulator\_events**
Fake billing state machine

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**invoice\_id**|uuid FK|Invoice|
|**event\_key**|uuid|Dedup|
|**simulated\_status**|payment\_status|Pending/Succeeded/Failed|
|**simulated\_at**|timestamptz|Timestamp|
|**reason\_code**|text|Test injected|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: invoice 1:N

Indexes (candidate DDL): UNIQUE(event\_key)

Invariants / constraints: Never collect payment credentials

Access patterns: test retries/webhooks
## **05 Trust & Safety / AI Moderation**
10 entities. Field format: attribute / PostgreSQL type / ý nghĩa. Nullable phải được quyết định bởi state machine; các optional được diễn giải trong column description, không coi tất cả NOT NULL.
### **1. community\_safety\_policies**
Configurable policy snapshot

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**community\_id**|uuid|Community logical|
|**policy\_version**|bigint|Version|
|**spam\_threshold**|numeric(5,4)|Score|
|**toxicity\_threshold**|numeric(5,4)|Score|
|**auto\_hide\_enabled**|boolean|Moderate-risk flag|
|**review\_required**|boolean|Human approval|
|**language\_codes**|text[]|Supported language|
|**rules\_json**|jsonb|Versioned DSL|
|**created\_by\_user\_id**|uuid|Actor|
|**activated\_at**|timestamptz|Effective|
|**retired\_at**|timestamptz|Prior policy|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: policy history 1:N

Indexes (candidate DDL): UNIQUE(community\_id,policy\_version); INDEX(community\_id,activated\_at DESC)

Invariants / constraints: No unsafe automatic permanent ban

Access patterns: load active policy
### **2. moderation\_reports**
User-submitted reports

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**community\_id**|uuid|Tenant|
|**channel\_id**|uuid|Channel|
|**message\_id**|uuid|Reported message logical|
|**reported\_user\_id**|uuid|Subject|
|**reporter\_user\_id**|uuid|Actor|
|**reason**|report\_reason|Spam/Harassment/etc|
|**detail**|text|Restricted|
|**evidence\_object\_key**|text|Optional|
|**state**|report\_state|Open/Triaged/Resolved/Dismissed|
|**reported\_at**|timestamptz|Report|
|**dedup\_fingerprint**|bytea|Duplicate reduction|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: report -> case N:1

Indexes (candidate DDL): INDEX(community\_id,state,reported\_at DESC); INDEX(message\_id,reported\_at DESC)

Invariants / constraints: ACL at submission and moderator viewing

Access patterns: moderator queue
### **3. moderation\_cases**
Human review aggregate

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**community\_id**|uuid|Tenant|
|**subject\_type**|moderation\_subject|Message/User/Channel|
|**subject\_id**|uuid|Logical ref|
|**case\_state**|case\_state|Open/Investigating/Actioned/Closed|
|**priority**|smallint|Urgency|
|**assigned\_to\_user\_id**|uuid|Moderator|
|**opened\_at**|timestamptz|Start|
|**resolved\_at**|timestamptz|Done|
|**policy\_version**|bigint|Snapshot|
|**summary\_redacted**|text|Safe synopsis|
|**decision\_reason**|text|Audit explanation|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: cases 1:N reports/actions/classifications

Indexes (candidate DDL): INDEX(community\_id,case\_state,priority DESC,opened\_at); INDEX(subject\_type,subject\_id)

Invariants / constraints: Do not grant AI edit rights to case decision

Access patterns: open triage work
### **4. moderation\_case\_reports**
Many report links per case

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**case\_id**|uuid FK|Case|
|**report\_id**|uuid FK|Report|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: cases N:M reports

Indexes (candidate DDL): UNIQUE(case\_id,report\_id)

Invariants / constraints: Avoid repeated case inflation

Access patterns: get reports for case
### **5. moderation\_classifications**
Model/rule evidence for decisions

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**community\_id**|uuid|Tenant|
|**message\_id**|uuid|Source|
|**content\_revision**|integer|Content version|
|**classifier\_kind**|classifier\_kind|Rule/ML/LLM|
|**model\_release\_id**|uuid|Data context logical|
|**policy\_version**|bigint|Policy snapshot|
|**label**|moderation\_label|Spam/Abuse/Safe/Unknown|
|**score**|numeric(6,5)|Calibrated probability|
|**threshold**|numeric(6,5)|Decision threshold|
|**language\_code**|text|Detection|
|**features\_hash**|bytea|Provenance|
|**inference\_ms**|integer|Latency|
|**token\_input**|integer|LLM usage|
|**token\_output**|integer|LLM usage|
|**classified\_at**|timestamptz|Time|
|**expires\_at**|timestamptz|Data limit|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: message logical 1:N scores

Indexes (candidate DDL): UNIQUE(message\_id,content\_revision,classifier\_kind,model\_release\_id) NULLS NOT DISTINCT; INDEX(community\_id,label,classified\_at DESC)

Invariants / constraints: Not unreviewed proof; confidence calibration

Access patterns: retrieval for case
### **6. moderation\_actions**
Human-approved enforcement record

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**case\_id**|uuid FK|Case|
|**community\_id**|uuid|Tenant|
|**subject\_type**|moderation\_subject|Type|
|**subject\_id**|uuid|Target|
|**action\_type**|action\_type|Hide/Timeout/Kick/Ban|
|**state**|action\_state|Proposed/Approved/Executed/Reverted|
|**proposed\_by**|decision\_actor|Rule/Model/Human|
|**approved\_by\_user\_id**|uuid|Reviewer|
|**executed\_by\_user\_id**|uuid|System/human|
|**effective\_at**|timestamptz|Start|
|**expires\_at**|timestamptz|End|
|**reason\_code**|text|Policy reason|
|**idempotency\_key**|uuid|Execution dedup|
|**reverted\_at**|timestamptz|Undo|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: case 1:N

Indexes (candidate DDL): UNIQUE(idempotency\_key); INDEX(community\_id,subject\_id,state)

Invariants / constraints: Permanent ban requires policy approval

Access patterns: execute/revert
### **7. moderation\_appeals**
Appeals/overturn feedback

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**action\_id**|uuid FK|Enforcement|
|**appellant\_user\_id**|uuid|Actor|
|**state**|appeal\_state|Open/UnderReview/Granted/Rejected|
|**reason**|text|Restricted|
|**reviewer\_user\_id**|uuid|Human|
|**reviewed\_at**|timestamptz|Result|
|**outcome\_reason**|text|Feedback|
|**submitted\_at**|timestamptz|Time|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: action 1:N

Indexes (candidate DDL): INDEX(state,submitted\_at); INDEX(action\_id)

Invariants / constraints: Track overturn model quality

Access patterns: queue appeals
### **8. spam\_rate\_counters**
Durable coarse abuse facts only

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**actor\_user\_id**|uuid|Actor|
|**community\_id**|uuid|Scope|
|**window\_start**|timestamptz|Bucket|
|**message\_count**|bigint|Count|
|**distinct\_channels**|integer|Approximate|
|**risk\_score**|numeric(6,5)|Aggregate|
|**last\_violation\_at**|timestamptz|Timestamp|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: identity logical ref

Indexes (candidate DDL): UNIQUE(actor\_user\_id,community\_id,window\_start)

Invariants / constraints: Hot fine-grained counters in Redis; reconciliation

Access patterns: abuse review
### **9. ai\_agent\_runs**
Bounded autonomous triage invocation

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**community\_id**|uuid|Tenant|
|**case\_id**|uuid FK|Case|
|**requested\_by\_user\_id**|uuid|Actor|
|**purpose**|agent\_purpose|SafetyTriage|
|**state**|agent\_run\_state|Pending/Running/WaitingApproval/Succeeded/Failed|
|**policy\_version**|bigint|Policy snapshot|
|**prompt\_template\_version**|text|Version|
|**model\_id**|text|Provider/model|
|**input\_tokens**|integer|Usage|
|**output\_tokens**|integer|Usage|
|**cost\_microunits**|bigint|Cost|
|**tool\_call\_count**|integer|Bound|
|**started\_at**|timestamptz|Start|
|**ended\_at**|timestamptz|End|
|**failure\_code**|text|Diagnosis|
|**approval\_required**|boolean|Control|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: case 1:N agent runs

Indexes (candidate DDL): INDEX(community\_id,created\_at DESC); INDEX(state,started\_at)

Invariants / constraints: Runs are auditable and scoped

Access patterns: agent ops metrics
### **10. ai\_agent\_tool\_calls**
Typed tool evidence

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**run\_id**|uuid FK|Agent run|
|**tool\_name**|text|Allowlisted name|
|**tool\_version**|text|Contract|
|**call\_seq**|integer|Order|
|**request\_hash**|bytea|Redacted args digest|
|**result\_hash**|bytea|Digest|
|**authorization\_decision**|auth\_result|Allowed/Denied|
|**latency\_ms**|integer|Cost|
|**input\_tokens**|integer|Usage|
|**output\_tokens**|integer|Usage|
|**called\_at**|timestamptz|Time|
|**error\_code**|text|Failure|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: run 1:N

Indexes (candidate DDL): UNIQUE(run\_id,call\_seq); INDEX(run\_id,call\_seq)

Invariants / constraints: Never store arbitrary sensitive tool payload

Access patterns: forensic trace
## **06 Search & Knowledge / ELK / RAG**
7 entities. Field format: attribute / PostgreSQL type / ý nghĩa. Nullable phải được quyết định bởi state machine; các optional được diễn giải trong column description, không coi tất cả NOT NULL.
### **1. search\_projection\_ledger**
Authoritative indexer progress per source event

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**source\_context**|text|Publisher|
|**source\_entity\_type**|text|Message/etc|
|**source\_entity\_id**|uuid|Entity|
|**content\_revision**|bigint|Version|
|**source\_event\_id**|uuid|Dedup|
|**tenant\_id**|uuid|Community|
|**index\_alias**|text|Alias|
|**indexed\_at**|timestamptz|Success|
|**index\_status**|index\_status|Pending/Indexed/Failed/Tombstoned|
|**attempts**|integer|Retry|
|**last\_error\_code**|text|Failure|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: logical source refs

Indexes (candidate DDL): UNIQUE(source\_context,source\_entity\_id,content\_revision); UNIQUE(source\_event\_id); INDEX(index\_status,created\_at)

Invariants / constraints: Revision compare prevents late overwrite

Access patterns: track search lag
### **2. knowledge\_sources**
RAG corpus ingestion control

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**community\_id**|uuid|Tenant|
|**channel\_id**|uuid|ACL scope|
|**source\_type**|knowledge\_source\_type|Message/Document|
|**source\_entity\_id**|uuid|Source logical|
|**content\_revision**|integer|Latest|
|**visibility**|channel\_visibility|Scope|
|**acl\_policy\_version**|bigint|Watermark|
|**source\_created\_at**|timestamptz|Origin|
|**source\_updated\_at**|timestamptz|Origin update|
|**deletion\_state**|deletion\_state|Active/Pending/Purged|
|**retention\_until**|timestamptz|Expiry|
|**content\_hash**|bytea|Revision proof|
|**language\_code**|varchar(16)|Locale|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: source 1:N chunks

Indexes (candidate DDL): UNIQUE(source\_type,source\_entity\_id,content\_revision); INDEX(community\_id,channel\_id,source\_updated\_at DESC)

Invariants / constraints: Never answer without independent final ACL

Access patterns: reindex authorized source
### **3. knowledge\_chunks**
Versioned chunk provenance (vectors may live ELK)

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**knowledge\_source\_id**|uuid FK|Source|
|**chunk\_ordinal**|integer|Position|
|**chunk\_text**|text|Minimized restricted text|
|**token\_count**|integer|Embedding budget|
|**offset\_start**|integer|Start|
|**offset\_end**|integer|End|
|**content\_hash**|bytea|Chunk hash|
|**embedding\_model\_version**|text|Model|
|**embedding\_dim**|integer|Dim|
|**vector\_ref**|text|ELK doc ref or pgvector|
|**vector\_state**|embedding\_state|Pending/Ready/Failed|
|**acl\_policy\_version**|bigint|Source ACL watermark|
|**indexed\_at**|timestamptz|Indexed|
|**expires\_at**|timestamptz|Retention|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: source 1:N chunks

Indexes (candidate DDL): UNIQUE(knowledge\_source\_id,chunk\_ordinal,embedding\_model\_version); INDEX(vector\_state,created\_at)

Invariants / constraints: Prefer separate restricted store, no indiscriminate duplicates

Access patterns: fetch citations/chunks
### **4. rag\_query\_audit**
RAG request accounting/provenance

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**requester\_user\_id**|uuid|Identity|
|**community\_id**|uuid|Tenant|
|**query\_hash**|bytea|No raw query by default|
|**query\_language**|text|Locale|
|**agent\_or\_route**|text|RAG route|
|**model\_id**|text|Model|
|**retriever\_version**|text|Version|
|**policy\_version**|bigint|ACL snapshot|
|**retrieved\_count**|integer|Candidates|
|**authorized\_count**|integer|Post-filter|
|**denied\_count**|integer|ACL excluded|
|**answer\_state**|answer\_state|Answered/Abstained/Denied/Failed|
|**ttft\_ms**|integer|Latency|
|**total\_latency\_ms**|integer|Latency|
|**input\_tokens**|integer|Usage|
|**output\_tokens**|integer|Usage|
|**cached\_tokens**|integer|Provider cache|
|**cost\_microunits**|bigint|Charge estimate|
|**grounded\_score**|numeric(6,5)|Eval|
|**created\_at\_source**|timestamptz|Query time|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: audit 1:N citation refs

Indexes (candidate DDL): INDEX(community\_id,created\_at DESC); INDEX(requester\_user\_id,created\_at DESC)

Invariants / constraints: Avoid storing raw prompts for privacy

Access patterns: audit bill/quality
### **5. rag\_answer\_citations**
Source evidence tied to request

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**rag\_query\_id**|uuid FK|Audit|
|**knowledge\_source\_id**|uuid FK|Source|
|**chunk\_id**|uuid FK|Chunk|
|**rank**|smallint|Retrieved rank|
|**source\_revision**|integer|Revision|
|**citation\_span**|text|Limited snippet|
|**acl\_checked\_at**|timestamptz|Final check|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: query 1:N

Indexes (candidate DDL): UNIQUE(rag\_query\_id,chunk\_id); INDEX(knowledge\_source\_id)

Invariants / constraints: Citation cannot grant access

Access patterns: verify answer evidence
### **6. rag\_feedback**
Explicit human feedback/evaluation

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**rag\_query\_id**|uuid FK|Audit|
|**user\_id**|uuid|Reviewer|
|**rating**|smallint|1-5|
|**issue\_type**|rag\_issue\_type|Wrong/Outdated/Missing/Citation|
|**comment**|text|Optional redacted|
|**submitted\_at**|timestamptz|Time|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: query 1:N

Indexes (candidate DDL): UNIQUE(rag\_query\_id,user\_id); INDEX(issue\_type,submitted\_at)

Invariants / constraints: Re-consent for training

Access patterns: quality set
### **7. search\_index\_definitions**
ELK schema/aliases versions

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**alias\_name**|varchar(100)|App alias|
|**physical\_index\_name**|text|Concrete version|
|**schema\_version**|integer|Mapping revision|
|**analyzer\_version**|text|VN/EN lexical analyzer|
|**vector\_dimensions**|integer|Embedding dimension|
|**write\_enabled**|boolean|Write alias|
|**read\_enabled**|boolean|Read alias|
|**build\_state**|index\_build\_state|Building/Active/Retired|
|**cutover\_at**|timestamptz|Flip|
|**document\_count**|bigint|Projection count|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: one alias : many index generations

Indexes (candidate DDL): UNIQUE(physical\_index\_name); INDEX(alias\_name,build\_state)

Invariants / constraints: Dual-write/reindex then atomic alias cutover

Access patterns: index operations
## **07 Discovery & Recommendation**
9 entities. Field format: attribute / PostgreSQL type / ý nghĩa. Nullable phải được quyết định bởi state machine; các optional được diễn giải trong column description, không coi tất cả NOT NULL.
### **1. community\_discovery\_profiles**
Public candidate snapshot respecting visibility

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**community\_id**|uuid|Community logical|
|**visibility**|community\_visibility|Public/Unlisted/Private|
|**name\_snapshot**|text|Display|
|**description\_snapshot**|text|Summary|
|**language\_codes**|text[]|Locales|
|**region\_code**|varchar(12)|Optional|
|**member\_count**|bigint|Approximate|
|**active\_members\_7d**|bigint|Metric|
|**message\_count\_7d**|bigint|Metric|
|**topic\_keys**|text[]|Taxonomy|
|**safety\_score**|numeric(6,5)|Quality|
|**report\_rate\_30d**|numeric(10,6)|Safety|
|**is\_recommendable**|boolean|Opt-out/admin policy|
|**feature\_updated\_at**|timestamptz|Freshness|
|**source\_policy\_version**|bigint|Version|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: logical community 1:1

Indexes (candidate DDL): UNIQUE(community\_id); INDEX(is\_recommendable,language\_codes); INDEX(feature\_updated\_at)

Invariants / constraints: Never expose private candidate in public rec

Access patterns: cold-start candidate recall
### **2. community\_topics**
Taxonomy content labels

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**topic\_key**|varchar(100)|Natural key|
|**parent\_topic\_id**|uuid FK|Taxonomy hierarchy|
|**display\_name**|text|Label|
|**language\_code**|varchar(16)|Locale|
|**topic\_embedding\_ref**|text|Search store|
|**active**|boolean|Controlled vocabulary|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: topic N:M community

Indexes (candidate DDL): UNIQUE(topic\_key,language\_code)

Invariants / constraints: Version taxonomy

Access patterns: topic browsing
### **3. community\_topic\_assignments**
Community-topic weighted tags

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**community\_id**|uuid|Logical ref|
|**topic\_id**|uuid FK|Topic|
|**score**|numeric(6,5)|Strength|
|**source**|topic\_source|Admin/Classifier|
|**model\_release\_id**|uuid|Source model|
|**updated\_at\_source**|timestamptz|Freshness|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: N:M

Indexes (candidate DDL): UNIQUE(community\_id,topic\_id,source); INDEX(topic\_id,score DESC)

Invariants / constraints: Classifier weights not authoritative category

Access patterns: content-based recall
### **4. user\_recommendation\_preferences**
Per-user rec policy

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**user\_id**|uuid|Identity|
|**opt\_in**|boolean|Personalization flag|
|**allow\_implicit\_signals**|boolean|Behavior allowed|
|**languages**|text[]|Preferred|
|**excluded\_topic\_keys**|text[]|Not interested|
|**excluded\_community\_ids**|uuid[]|Small denylists; large separate|
|**exploration\_ratio**|numeric(4,3)|Exploration bound|
|**updated\_at\_source**|timestamptz|Update|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: user logical 1:1

Indexes (candidate DDL): UNIQUE(user\_id)

Invariants / constraints: Consent must gate pipeline, not only serving

Access patterns: resolve recommendation eligibility
### **5. user\_community\_exclusions**
Unlimited mute/hide/block features

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**user\_id**|uuid|Identity|
|**community\_id**|uuid|Community|
|**exclusion\_reason**|exclusion\_reason|Joined/Hidden/Blocked/Reported|
|**expires\_at**|timestamptz|Optional|
|**created\_at\_source**|timestamptz|Timestamp|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: user logical 1:N

Indexes (candidate DDL): UNIQUE(user\_id,community\_id,exclusion\_reason); INDEX(user\_id,exclusion\_reason)

Invariants / constraints: Never recommend joined/private/blocked

Access patterns: candidate filter
### **6. recommendation\_requests**
Request-level experiment provenance

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**user\_id**|uuid|Target|
|**request\_id**|uuid|Idempotency/tracing|
|**surface**|recommendation\_surface|Home/Search/Sidebar|
|**model\_release\_id**|uuid|Logical analytics model|
|**candidate\_generator\_version**|text|Generation logic|
|**ranker\_version**|text|Ranking logic|
|**experiment\_key**|text|A/B test|
|**experiment\_variant**|text|Arm|
|**policy\_version**|bigint|Privacy gate|
|**served\_at**|timestamptz|Time|
|**fallback\_used**|boolean|Fallback|
|**p99\_path\_ms**|integer|Latency|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: request 1:N exposures

Indexes (candidate DDL): UNIQUE(request\_id); INDEX(user\_id,served\_at DESC)

Invariants / constraints: No deep work in request path

Access patterns: replay ranking decisions
### **7. recommendation\_impressions**
Exposure denominator essential for ML labels

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**request\_id**|uuid FK|Request|
|**user\_id**|uuid|Actor|
|**community\_id**|uuid|Recommended|
|**rank\_position**|integer|Rank|
|**score**|numeric(12,8)|Predicted relevance|
|**candidate\_source**|recall\_source|Popular/Content/Collaborative|
|**shown\_at**|timestamptz|Visible on screen|
|**clicked\_at**|timestamptz|Clicked|
|**joined\_at**|timestamptz|Conversion|
|**dismissed\_at**|timestamptz|Negative feedback|
|**propensity**|numeric(10,8)|Sampling probability|
|**model\_release\_id**|uuid|Model provenance|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: request 1:N

Indexes (candidate DDL): UNIQUE(request\_id,community\_id); INDEX(user\_id,shown\_at DESC); INDEX(community\_id,shown\_at DESC)

Invariants / constraints: Impression ≠ returned candidate; require viewability definition

Access patterns: train exposure->join
### **8. recommendation\_feedback**
Explicit feedback used as label

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**user\_id**|uuid|Actor|
|**community\_id**|uuid|Target|
|**feedback\_type**|rec\_feedback|Interested/NotInterested/Report|
|**reason\_code**|text|Optional|
|**source\_impression\_id**|uuid FK|Optional|
|**recorded\_at**|timestamptz|Business time|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: identity logical ref

Indexes (candidate DDL): INDEX(user\_id,recorded\_at DESC); UNIQUE(user\_id,community\_id,feedback\_type,source\_impression\_id) NULLS NOT DISTINCT

Invariants / constraints: Report not simply negative preference

Access patterns: read feedback and exclusions
### **9. candidate\_cache\_manifest**
Cached ranked cohort metadata

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**cohort\_key**|text|Hash(policy+locale+interests)|
|**model\_release\_id**|uuid|Model|
|**candidate\_ids**|uuid[]|Small capped list|
|**generated\_at**|timestamptz|Time|
|**expires\_at**|timestamptz|TTL|
|**source\_feature\_watermark**|timestamptz|Freshness|
|**generation\_ms**|integer|Cost|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: model logical ref

Indexes (candidate DDL): UNIQUE(cohort\_key,model\_release\_id); INDEX(expires\_at)

Invariants / constraints: Redis may hold list, DB is manifest

Access patterns: fast fallback
## **08 Media Control (OME)**
6 entities. Field format: attribute / PostgreSQL type / ý nghĩa. Nullable phải được quyết định bởi state machine; các optional được diễn giải trong column description, không coi tất cả NOT NULL.
### **1. media\_channels**
Live capability metadata

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**community\_id**|uuid|Tenant|
|**channel\_id**|uuid|Access resource|
|**media\_mode**|media\_mode|Broadcast/ScreenShare|
|**allow\_publish\_roles**|uuid[]|Policy refs|
|**max\_publishers**|smallint|Policy|
|**max\_viewers**|integer|Entitlement|
|**recording\_allowed**|boolean|Opt-in control|
|**state**|media\_channel\_state|Enabled/Disabled|
|**created\_by\_user\_id**|uuid|Admin|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: channel logical 1:1

Indexes (candidate DDL): UNIQUE(channel\_id); INDEX(community\_id,state)

Invariants / constraints: One-to-many broadcast; not generic multi-cam SFU

Access patterns: media config by channel
### **2. media\_sessions**
Broadcast lifecycle

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**media\_channel\_id**|uuid FK|Channel|
|**community\_id**|uuid|Tenant|
|**publisher\_user\_id**|uuid|Principal|
|**session\_state**|media\_session\_state|Scheduled/Starting/Live/Ended/Failed|
|**ingest\_protocol**|ingest\_protocol|RTMP/SRT/WebRTC|
|**stream\_key\_hash**|bytea|Never plaintext|
|**origin\_node\_id**|uuid FK|Node|
|**stream\_path**|text|OME path|
|**playback\_path**|text|Stable URL path|
|**started\_at**|timestamptz|Live start|
|**ended\_at**|timestamptz|End|
|**heartbeat\_at**|timestamptz|Health|
|**termination\_reason**|text|Code|
|**session\_epoch**|bigint|Fencing|
|**entitlement\_snapshot\_version**|bigint|Quota version|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: channel 1:N sessions

Indexes (candidate DDL): INDEX(media\_channel\_id,session\_state,started\_at DESC); UNIQUE(media\_channel\_id) WHERE session\_state IN (STARTING,LIVE)

Invariants / constraints: Only one live session per channel if policy

Access patterns: active playback session
### **3. media\_stream\_grants**
Short-lived publish/play tokens

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**media\_session\_id**|uuid FK|Session|
|**user\_id**|uuid|Viewer/publisher|
|**grant\_type**|stream\_grant\_type|Publish/Play|
|**token\_jti\_hash**|bytea|Unique hashed token id|
|**issued\_at**|timestamptz|Time|
|**expires\_at**|timestamptz|Short TTL|
|**revoked\_at**|timestamptz|Invalidation|
|**acl\_policy\_version**|bigint|Current grant|
|**max\_bitrate\_kbps**|integer|Plan gate|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: session 1:N

Indexes (candidate DDL): UNIQUE(token\_jti\_hash); INDEX(media\_session\_id,expires\_at)

Invariants / constraints: Revoke on ban/ACL change

Access patterns: grant validity
### **4. media\_nodes**
OME instance and capacity

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**node\_name**|text|Logical address|
|**zone**|text|Failure domain|
|**public\_endpoint**|text|Ingress gateway|
|**control\_endpoint**|text|Private admin|
|**capacity\_ingest\_mbps**|integer|Input budget|
|**capacity\_egress\_mbps**|integer|Egress budget|
|**max\_streams**|integer|Limit|
|**node\_state**|node\_state|Healthy/Draining/Unhealthy|
|**last\_heartbeat\_at**|timestamptz|Health|
|**software\_version**|text|OME release|
|**config\_revision**|text|Config hash|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: node 1:N sessions

Indexes (candidate DDL): UNIQUE(node\_name); INDEX(node\_state,last\_heartbeat\_at)

Invariants / constraints: Media plane independent of chat

Access patterns: placement decisions
### **5. media\_usage\_intervals**
Cost/quota measured usage

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**media\_session\_id**|uuid FK|Session|
|**subscriber\_id**|uuid|Entitlement owner|
|**interval\_start**|timestamptz|Start|
|**interval\_end**|timestamptz|End|
|**viewer\_seconds**|bigint|Usage|
|**bytes\_egress**|bigint|Traffic|
|**peak\_viewers**|integer|Peak|
|**source\_node\_id**|uuid FK|Node|
|**meter\_event\_id**|uuid|Dedup|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: session 1:N

Indexes (candidate DDL): UNIQUE(meter\_event\_id); INDEX(subscriber\_id,interval\_start DESC)

Invariants / constraints: Real metering must reconcile retries

Access patterns: usage billing & Ops
### **6. media\_recording\_artifacts**
Optional recorded media metadata

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**media\_session\_id**|uuid FK|Source|
|**recording\_state**|recording\_state|Disabled/Processing/Ready/Deleted|
|**consent\_policy\_version**|bigint|Snapshot|
|**object\_key**|text|Encrypted object|
|**size\_bytes**|bigint|Storage|
|**duration\_seconds**|integer|Length|
|**retention\_until**|timestamptz|Deletion|
|**created\_by\_user\_id**|uuid|Opt-in actor|
|**deleted\_at**|timestamptz|Removed|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: session 1:N

Indexes (candidate DDL): INDEX(media\_session\_id,recording\_state)

Invariants / constraints: Default off; consent + privacy review

Access patterns: retrieve authorized recording
## **09 Automation & Notification**
7 entities. Field format: attribute / PostgreSQL type / ý nghĩa. Nullable phải được quyết định bởi state machine; các optional được diễn giải trong column description, không coi tất cả NOT NULL.
### **1. notification\_preferences**
Per-channel notification config

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**user\_id**|uuid|Owner|
|**community\_id**|uuid|Optional scope|
|**channel\_id**|uuid|Optional scope|
|**scope\_type**|notification\_scope|Global/Community/Channel|
|**mute\_until**|timestamptz|Mute|
|**mentions\_only**|boolean|Filter|
|**deliver\_in\_app**|boolean|In-app|
|**deliver\_email**|boolean|Email|
|**quiet\_hours**|jsonb|Window timezone|
|**digest\_mode**|digest\_frequency|Frequency|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: user logical 1:N

Indexes (candidate DDL): UNIQUE(user\_id,scope\_type,community\_id,channel\_id) NULLS NOT DISTINCT

Invariants / constraints: scope precedence deterministic

Access patterns: delivery policy
### **2. notifications**
Durable user-visible inbox item

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**recipient\_user\_id**|uuid|Target|
|**community\_id**|uuid|Tenant|
|**channel\_id**|uuid|Scope|
|**source\_event\_id**|uuid|Event dedup|
|**notification\_type**|notification\_type|Mention/Reply/Invite/System|
|**actor\_user\_id**|uuid|Who|
|**object\_type**|text|Source|
|**object\_id**|uuid|Source logical|
|**title**|text|Presentation|
|**body\_preview**|text|Redacted|
|**priority**|smallint|Urgency|
|**state**|notification\_state|Pending/Delivered/Read/Cancelled|
|**delivered\_at**|timestamptz|Seen by service|
|**read\_at**|timestamptz|User read|
|**expires\_at**|timestamptz|Retention|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: notification 1:N deliveries

Indexes (candidate DDL): UNIQUE(recipient\_user\_id,source\_event\_id,notification\_type); INDEX(recipient\_user\_id,state,created\_at DESC)

Invariants / constraints: Revalidate ACL at click

Access patterns: inbox paging
### **3. notification\_deliveries**
Retries to push/email channels

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**notification\_id**|uuid FK|Parent|
|**transport**|delivery\_transport|InApp/WebPush/Email|
|**provider\_ref**|text|External token|
|**state**|delivery\_state|Pending/Retrying/Delivered/Failed|
|**attempt\_count**|integer|Attempts|
|**next\_attempt\_at**|timestamptz|Schedule|
|**last\_error\_code**|text|Diagnosis|
|**sent\_at**|timestamptz|Send|
|**delivered\_at**|timestamptz|Ack|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: notification 1:N

Indexes (candidate DDL): INDEX(state,next\_attempt\_at); UNIQUE(notification\_id,transport)

Invariants / constraints: At least once with transport-specific dedup

Access patterns: worker claim
### **4. webhook\_endpoints**
User automation destinations

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**community\_id**|uuid|Tenant|
|**created\_by\_user\_id**|uuid|Owner|
|**url\_ciphertext**|bytea|Encrypted endpoint|
|**secret\_ref**|text|Vault/Secrets reference|
|**state**|webhook\_state|Active/Paused/Revoked|
|**allowed\_event\_types**|text[]|Contract names|
|**rate\_limit\_per\_min**|integer|Tenant quota|
|**last\_success\_at**|timestamptz|Health|
|**last\_failure\_at**|timestamptz|Failure|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: community logical 1:N

Indexes (candidate DDL): INDEX(community\_id,state)

Invariants / constraints: SSRF protections; no secret plaintext

Access patterns: routing enabled endpoints
### **5. automation\_rules**
Declarative community workflow

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**community\_id**|uuid|Tenant|
|**name**|text|Rule title|
|**trigger\_event\_type**|text|Versioned name|
|**condition\_dsl**|jsonb|Bounded AST|
|**action\_dsl**|jsonb|Allowlisted action AST|
|**rule\_version**|integer|Immutable revision|
|**enabled**|boolean|Switch|
|**created\_by\_user\_id**|uuid|Actor|
|**last\_executed\_at**|timestamptz|Recent|
|**max\_runs\_per\_hour**|integer|Quota|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: rule 1:N executions

Indexes (candidate DDL): INDEX(community\_id,enabled,trigger\_event\_type)

Invariants / constraints: No arbitrary user code by default

Access patterns: matching triggers
### **6. automation\_executions**
Durable workflow execution

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**automation\_rule\_id**|uuid FK|Rule|
|**source\_event\_id**|uuid|Dedup|
|**community\_id**|uuid|Tenant|
|**execution\_state**|execution\_state|Pending/Running/Completed/Failed/Cancelled|
|**started\_at**|timestamptz|Start|
|**completed\_at**|timestamptz|End|
|**next\_attempt\_at**|timestamptz|Retry|
|**attempts**|integer|Count|
|**lease\_owner**|text|Worker|
|**lease\_until**|timestamptz|Lease|
|**error\_code**|text|Failure|
|**result\_json**|jsonb|Bounded redacted result|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: rule 1:N

Indexes (candidate DDL): UNIQUE(automation\_rule\_id,source\_event\_id); INDEX(execution\_state,next\_attempt\_at)

Invariants / constraints: Lease+fencing to prevent duplicate side effects

Access patterns: retries/operations
### **7. webhook\_deliveries**
Signed outbound requests

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**endpoint\_id**|uuid FK|Webhook|
|**source\_event\_id**|uuid|Dedup|
|**execution\_id**|uuid FK|Optional|
|**payload\_hash**|bytea|Audit|
|**state**|delivery\_state|Pending/Retrying/Delivered/Failed|
|**attempt\_count**|integer|Count|
|**next\_attempt\_at**|timestamptz|Due|
|**http\_status**|smallint|Last response|
|**last\_error\_code**|text|Classified|
|**last\_attempt\_at**|timestamptz|Time|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: endpoint 1:N

Indexes (candidate DDL): UNIQUE(endpoint\_id,source\_event\_id); INDEX(state,next\_attempt\_at)

Invariants / constraints: Signature timestamp/replay prevention

Access patterns: deliver webhook
## **10 Analytics & ML Data Products**
16 entities. Field format: attribute / PostgreSQL type / ý nghĩa. Nullable phải được quyết định bởi state machine; các optional được diễn giải trong column description, không coi tất cả NOT NULL.
### **1. collector\_event\_registry**
Schema registry for user/business events

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**event\_name**|varchar(120)|Name|
|**schema\_version**|integer|Semantic version|
|**schema\_json**|jsonb|JSON schema|
|**privacy\_class**|privacy\_class|Public/Internal/Restricted|
|**purpose**|processing\_purpose|Ops/Rec/Safety|
|**retention\_days**|integer|TTL|
|**event\_owner\_context**|text|Producer|
|**is\_active**|boolean|Acceptance gate|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: registry 1:N logical events

Indexes (candidate DDL): UNIQUE(event\_name,schema\_version)

Invariants / constraints: Contract validation before ingestion

Access patterns: event schema lookup
### **2. behavior\_events**
Append-only deduplicated product events (short retention)

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**event\_id**|uuid|Event id|
|**schema\_version**|integer|Contract|
|**event\_name**|varchar(120)|Event type|
|**actor\_user\_id**|uuid|Optional pseudonymized user|
|**community\_id**|uuid|Optional tenant|
|**channel\_id**|uuid|Optional resource|
|**target\_type**|varchar(80)|Target|
|**target\_id**|uuid|Target resource|
|**session\_id**|uuid|Short-lived client session|
|**request\_id**|uuid|Trace|
|**event\_time**|timestamptz|Client event time|
|**received\_at**|timestamptz|Server receipt|
|**consent\_snapshot\_version**|bigint|Consent event|
|**purpose**|processing\_purpose|Rec/Safety|
|**experiment\_key**|text|Variant|
|**properties**|jsonb|Validated bounded payload|
|**source\_service**|text|Provenance|
|**retention\_until**|timestamptz|Expire|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: raw event -> offline training

Indexes (candidate DDL): UNIQUE(event\_id) [if time partitioned use dedup registry]; INDEX(actor\_user\_id,event\_time DESC); INDEX(event\_name,event\_time DESC)

Invariants / constraints: No raw message body/PII in analytics; consent enforced at collector

Access patterns: incremental export + feature engineering
### **3. collector\_dedup\_registry**
Global dedup across partitions

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**event\_id**|uuid|Stable event key|
|**first\_seen\_at**|timestamptz|Receipt|
|**expires\_at**|timestamptz|Window|
|**status**|dedup\_status|Seen/Exported|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: one registry per event

Indexes (candidate DDL): UNIQUE(event\_id); INDEX(expires\_at)

Invariants / constraints: Separate from range partition unique limits

Access patterns: reject duplicate event
### **4. event\_export\_batches**
Object storage manifest/data lineage

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**batch\_key**|uuid|Export id|
|**bucket**|text|Local MinIO/S3|
|**object\_key**|text|Partitioned parquet path|
|**partition\_date**|date|dt|
|**event\_count**|bigint|Records|
|**first\_event\_at**|timestamptz|Min|
|**last\_event\_at**|timestamptz|Max|
|**sha256**|bytea|Integrity|
|**schema\_version**|integer|Export layout|
|**status**|export\_state|Preparing/Committed/Failed|
|**committed\_at**|timestamptz|Visible|
|**privacy\_policy\_version**|text|Policy|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: events N:1 batch

Indexes (candidate DDL): UNIQUE(bucket,object\_key); INDEX(partition\_date,status)

Invariants / constraints: Atomic object + manifest commit semantics

Access patterns: incremental datasets
### **5. datasets**
ML dataset logical definition

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**dataset\_key**|text|Stable name|
|**purpose**|processing\_purpose|Rec/Safety|
|**owner\_context**|text|Producer|
|**feature\_schema\_version**|text|Schema|
|**label\_definition**|text|Avoid leakage|
|**retention\_days**|integer|Policy|
|**state**|dataset\_state|Active/Deprecated|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: dataset 1:N versions

Indexes (candidate DDL): UNIQUE(dataset\_key)

Invariants / constraints: Purpose-bound datasets

Access patterns: dataset registry
### **6. dataset\_versions**
Immutable training snapshot

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**dataset\_id**|uuid FK|Dataset|
|**version\_label**|text|Version|
|**object\_prefix**|text|Parquet snapshot|
|**snapshot\_cutoff\_at**|timestamptz|Temporal cutoff|
|**row\_count**|bigint|Count|
|**positive\_label\_count**|bigint|Class balance|
|**feature\_schema\_hash**|bytea|Integrity|
|**split\_strategy**|text|Temporal/user holdout|
|**train\_window\_start**|timestamptz|Start|
|**train\_window\_end**|timestamptz|End|
|**created\_by\_job\_id**|uuid|Job|
|**consent\_filter\_version**|text|Policy|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: dataset 1:N

Indexes (candidate DDL): UNIQUE(dataset\_id,version\_label)

Invariants / constraints: No future-label leakage

Access patterns: reproduce training
### **7. feature\_definitions**
Feature registry contracts

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**feature\_key**|text|Stable|
|**entity\_type**|feature\_entity\_type|User/Community/UserCommunity|
|**data\_type**|feature\_data\_type|Float/Int/Vector/Categorical|
|**window\_seconds**|bigint|Aggregation window|
|**default\_value**|jsonb|Fallback|
|**ttl\_seconds**|bigint|Online freshness|
|**transformation\_version**|text|Version|
|**owner\_context**|text|Producer|
|**privacy\_class**|privacy\_class|PII profile|
|**is\_active**|boolean|Registered|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: definition 1:N snapshots

Indexes (candidate DDL): UNIQUE(feature\_key,transformation\_version)

Invariants / constraints: Training-serving parity contract

Access patterns: feature plan
### **8. user\_feature\_snapshots**
Materialized non-sensitive user features

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**user\_id**|uuid|Pseudonymized|
|**feature\_set\_version**|text|Semantic version|
|**calculated\_at**|timestamptz|Point-in-time|
|**expires\_at**|timestamptz|TTL|
|**top\_topics**|jsonb|Sparse scores|
|**activity\_days\_30d**|smallint|Aggregate|
|**joined\_community\_count**|integer|Count|
|**locale**|varchar(16)|Language|
|**cold\_start**|boolean|Candidate strategy|
|**source\_watermark**|timestamptz|Freshness|
|**consent\_version**|bigint|Eligibility|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: identity logical 1:N

Indexes (candidate DDL): UNIQUE(user\_id,feature\_set\_version,calculated\_at); INDEX(user\_id,calculated\_at DESC)

Invariants / constraints: Must delete on opt-out

Access patterns: online features by user
### **9. community\_feature\_snapshots**
Materialized community signals

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**community\_id**|uuid|Community|
|**feature\_set\_version**|text|Semantic version|
|**calculated\_at**|timestamptz|Point-in-time|
|**active\_users\_7d**|bigint|Aggregate|
|**join\_rate\_7d**|numeric(12,6)|Trend|
|**retention\_7d**|numeric(7,6)|Outcome|
|**message\_velocity\_1h**|numeric(16,6)|Activity|
|**report\_rate\_30d**|numeric(10,6)|Safety|
|**topic\_vector\_ref**|text|Embedding ref|
|**source\_watermark**|timestamptz|Last data|
|**is\_public**|boolean|Eligibility|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: community logical 1:N

Indexes (candidate DDL): UNIQUE(community\_id,feature\_set\_version,calculated\_at); INDEX(community\_id,calculated\_at DESC)

Invariants / constraints: Watch feature skew and freshness

Access patterns: rank candidates
### **10. user\_community\_feature\_snapshots**
Sparse pair features for ranking

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**user\_id**|uuid|Pseudonymized|
|**community\_id**|uuid|Community|
|**feature\_set\_version**|text|Version|
|**calculated\_at**|timestamptz|Point-in-time|
|**topic\_overlap**|numeric(7,6)|Similarity|
|**language\_match**|boolean|Locale|
|**prior\_impressions\_30d**|integer|Fatigue|
|**prior\_clicks\_30d**|integer|Engagement|
|**mutual\_community\_count**|integer|Graph overlap|
|**distance\_embedding**|numeric(12,8)|Feature|
|**label\_joined\_7d**|boolean|TRAIN ONLY avoid inference leakage|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: pair logical 1:N

Indexes (candidate DDL): INDEX(user\_id,calculated\_at DESC); INDEX(community\_id,calculated\_at DESC)

Invariants / constraints: Do not materialize all O(users×communities) pairs; candidates only

Access patterns: training candidates
### **11. training\_jobs**
Reproducible ML job metadata

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**job\_kind**|training\_job\_kind|Feature/Train/Eval|
|**dataset\_version\_id**|uuid FK|Snapshot|
|**status**|training\_job\_state|Queued/Running/Succeeded/Failed|
|**started\_at**|timestamptz|Start|
|**finished\_at**|timestamptz|Finish|
|**git\_sha**|char(40)|Code provenance|
|**container\_digest**|text|Image pin|
|**config\_hash**|bytea|Hyperparameters|
|**random\_seed**|integer|Reproduce|
|**hardware\_class**|text|CPU/GPU|
|**metrics\_json**|jsonb|Bounded metrics|
|**error\_code**|text|Diagnosis|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: dataset version 1:N

Indexes (candidate DDL): INDEX(status,created\_at); INDEX(dataset\_version\_id,created\_at DESC)

Invariants / constraints: Reproducible inputs and code

Access patterns: training ops
### **12. model\_registry**
Stable model identity

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**model\_key**|text|Model family|
|**model\_task**|model\_task|Moderation/Recommendation/Embedding|
|**owner\_context**|text|Owner|
|**description**|text|Usage|
|**state**|model\_state|Active/Deprecated|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: registry 1:N releases

Indexes (candidate DDL): UNIQUE(model\_key)

Invariants / constraints: Do not store secrets

Access patterns: list models
### **13. model\_releases**
Immutable model artifacts + rollout config

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**model\_id**|uuid FK|Registry|
|**release\_tag**|text|Version|
|**artifact\_bucket**|text|MinIO/S3|
|**artifact\_key**|text|Location|
|**artifact\_digest**|bytea|Hash|
|**training\_job\_id**|uuid FK|Job|
|**dataset\_version\_id**|uuid FK|Dataset|
|**framework**|text|Runtime|
|**feature\_schema\_version**|text|Compatibility|
|**status**|model\_release\_state|Staging/Canary/Production/Retired|
|**canary\_percent**|numeric(5,2)|Traffic|
|**activated\_at**|timestamptz|Activation|
|**retired\_at**|timestamptz|Retired|
|**approval\_actor\_id**|uuid|Human|
|**latency\_p99\_ms**|integer|Eval|
|**quality\_metrics\_json**|jsonb|Precision/recall/ndcg|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: model 1:N

Indexes (candidate DDL): UNIQUE(model\_id,release\_tag); INDEX(model\_id,status)

Invariants / constraints: Rollback pointer atomically

Access patterns: resolve deployed model
### **14. offline\_evaluations**
Quality/regression evidence

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**model\_release\_id**|uuid FK|Candidate|
|**dataset\_version\_id**|uuid FK|Eval dataset|
|**eval\_kind**|eval\_kind|PrecisionRecall/NDCG/Safety|
|**metrics\_json**|jsonb|Audited metrics|
|**slice\_metrics\_json**|jsonb|Language/cohort|
|**sample\_count**|integer|Statistical size|
|**baseline\_release\_id**|uuid|Comparison|
|**pass\_gate**|boolean|Promote gate|
|**evaluation\_at**|timestamptz|Time|
|**report\_object\_key**|text|Audit artifact|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: release 1:N

Indexes (candidate DDL): INDEX(model\_release\_id,evaluation\_at DESC)

Invariants / constraints: No model promotion without gate

Access patterns: model comparison
### **15. model\_prediction\_logs**
Sampled anonymized serving logs

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**request\_id**|uuid|Trace ID|
|**model\_release\_id**|uuid FK|Release|
|**task**|model\_task|Type|
|**input\_feature\_hash**|bytea|Digest|
|**output\_label**|text|Redacted|
|**score**|numeric(12,8)|Prediction|
|**fallback\_used**|boolean|Fallback|
|**latency\_ms**|integer|Latency|
|**input\_tokens**|integer|LLM optional|
|**output\_tokens**|integer|LLM optional|
|**cost\_microunits**|bigint|Usage|
|**predicted\_at**|timestamptz|Time|
|**expires\_at**|timestamptz|TTL|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: release 1:N

Indexes (candidate DDL): INDEX(model\_release\_id,predicted\_at DESC)

Invariants / constraints: Sampling and retention; do not store content

Access patterns: monitor drift/cost
### **16. consent\_change\_events**
Auditable privacy opt-in/out propagation

|**Attribute**|**Data type**|**Semantic / usage**|
| :- | :- | :- |
|**id**|uuid PK|Stable identity|
|**user\_id**|uuid|Actor|
|**consent\_version**|bigint|Monotonic|
|**consent\_type**|consent\_type|Behavior/AI/Training|
|**allowed**|boolean|Current change|
|**source\_event\_id**|uuid|Dedup|
|**effective\_at**|timestamptz|Instant|
|**propagated\_at**|timestamptz|Downstreams|
|**purge\_completed\_at**|timestamptz|Erasure|
|**created\_at**|timestamptz|UTC creation|
|**updated\_at**|timestamptz|UTC modification|
|**version**|bigint|Optimistic locking|

Relationships: identity logical 1:N

Indexes (candidate DDL): UNIQUE(user\_id,consent\_type,consent\_version); UNIQUE(source\_event\_id)

Invariants / constraints: Opt-out stops ingestion before asynchronous deletion completes

Access patterns: GDPR/local-policy evidence
# **3. Infrastructure tables (mỗi write context sở hữu bản riêng)**
## **outbox\_events**
event\_id uuid PK, aggregate\_type text, aggregate\_id uuid, aggregate\_version bigint, event\_type text, schema\_version int, occurred\_at timestamptz, created\_at timestamptz NOT NULL, payload jsonb, headers jsonb, traceparent text, causal\_event\_id uuid, published\_at timestamptz, attempts int, next\_attempt\_at timestamptz, lease\_owner text, lease\_until timestamptz, failure\_code text

Rationale: atomic insert with aggregate mutation; partial index WHERE published\_at IS NULL on next\_attempt\_at and created\_at; retry idempotent

Candidate semantics: `occurred_at` là thời điểm business event; `created_at` do owner ghi khi INSERT outbox row và giữ nguyên qua retry. Không dùng hai timestamp này để suy ra commit order hoặc thay aggregate version/channel sequence. Cơ chế cấp timestamp phải được chốt khi viết migration; `now()` của PostgreSQL là thời điểm bắt đầu transaction, không phải thời điểm commit hay đồng hồ INSERT chính xác. [PostgreSQL — date/time functions](https://www.postgresql.org/docs/18/functions-datetime.html). Đây là sửa candidate schema/index, chưa có physical DDL được áp dụng.
## **consumer\_inbox**
consumer\_name text, source\_event\_id uuid, first\_received\_at timestamptz, processed\_at timestamptz, result\_hash bytea, attempts integer, state text, next\_attempt\_at timestamptz, lease\_until timestamptz

Rationale: PK(consumer\_name,source\_event\_id); at-least-once message delivery; state transition and effects same local transaction
## **schema\_migrations**
version varchar(120) PK, checksum bytea, applied\_at timestamptz, code\_sha text, expand\_contract\_phase text

Rationale: one migration tool identity per context; forbid cross-owner DDL
# **4. Master enums / state machines**

|**Enum / type**|**Allowed values / design note**|
| :- | :- |
|**user\_status**|ACTIVE,SUSPENDED,DEACTIVATED,DELETION\_PENDING,DELETED|
|**visibility**|PUBLIC,PRIVATE,UNLISTED|
|**digest\_frequency**|OFF,INSTANT,DAILY,WEEKLY|
|**interest\_source**|EXPLICIT,IMPORTED|
|**block\_reason**|USER\_CHOICE,SAFETY|
|**deletion\_state**|REQUESTED,SCHEDULED,PROCESSING,PAUSED\_LEGAL\_HOLD,COMPLETED,FAILED|
|**community\_visibility**|PUBLIC,PRIVATE,UNLISTED|
|**join\_policy**|OPEN,APPROVAL,INVITE\_ONLY|
|**community\_state**|ACTIVE,ARCHIVED,DELETING,DELETED|
|**membership\_status**|INVITED,PENDING,ACTIVE,LEFT,KICKED,BANNED|
|**resource\_state**|ACTIVE,ARCHIVED,DELETED|
|**channel\_type**|TEXT,ANNOUNCEMENT,LIVE|
|**channel\_visibility**|INHERIT,PUBLIC,PRIVATE|
|**principal\_type**|ROLE,MEMBER|
|**invite\_state**|ACTIVE,REVOKED,EXPIRED|
|**invite\_result**|ACCEPTED,DENIED|
|**ban\_state**|ACTIVE,REVOKED,EXPIRED|
|**transfer\_state**|PENDING,ACCEPTED,EXPIRED,CANCELLED|
|**resource\_type**|COMMUNITY,CATEGORY,CHANNEL,MEMBERSHIP,ROLE|
|**policy\_action**|GRANT,DENY,ROLE\_CHANGE,CHANNEL\_CHANGE,BAN,OWNER\_TRANSFER|
|**message\_format**|PLAIN,MARKDOWN|
|**message\_kind**|USER,SYSTEM,BOT|
|**message\_status**|ACTIVE,DELETED,HIDDEN|
|**delete\_reason**|USER,MODERATOR,RETENTION,LEGAL|
|**moderation\_state**|VISIBLE,PENDING,RESTRICTED|
|**thread\_state**|OPEN,LOCKED,ARCHIVED|
|**mention\_type**|USER,ROLE,EVERYONE|
|**scan\_state**|PENDING,CLEAN,QUARANTINED,FAILED|
|**upload\_state**|INITIATED,UPLOADED,FINALIZED,ABORTED|
|**job\_state**|PENDING,RUNNING,FAILED,DONE|
|**plan\_scope**|USER,COMMUNITY|
|**plan\_state**|DRAFT,ACTIVE,RETIRED|
|**billing\_period**|MONTHLY,YEARLY|
|**quota\_period**|DAY,MONTH,CONCURRENT|
|**overage\_policy**|REJECT,THROTTLE,BILL|
|**subscriber\_type**|USER,COMMUNITY|
|**subscription\_status**|TRIALING,ACTIVE,PAST\_DUE,CANCELED,EXPIRED|
|**transition\_cause**|RENEWAL,CANCEL,PAYMENT,UPGRADE,DOWNGRADE,TRIAL\_END|
|**reservation\_state**|RESERVED,COMMITTED,RELEASED,EXPIRED|
|**invoice\_status**|DRAFT,ISSUED,PAID,VOID|
|**payment\_status**|PENDING,SUCCEEDED,FAILED|
|**report\_reason**|SPAM,HARASSMENT,HATE,IMPERSONATION,OTHER|
|**report\_state**|OPEN,TRIAGED,RESOLVED,DISMISSED|
|**moderation\_subject**|MESSAGE,USER,CHANNEL|
|**case\_state**|OPEN,INVESTIGATING,ACTIONED,CLOSED|
|**classifier\_kind**|RULE,ML,LLM|
|**moderation\_label**|SAFE,SPAM,TOXIC,ABUSE,UNKNOWN|
|**action\_type**|HIDE,TIMEOUT,KICK,BAN,WARN|
|**action\_state**|PROPOSED,APPROVED,EXECUTED,REVERTED|
|**decision\_actor**|RULE,MODEL,HUMAN|
|**appeal\_state**|OPEN,UNDER\_REVIEW,GRANTED,REJECTED|
|**agent\_purpose**|SAFETY\_TRIAGE|
|**agent\_run\_state**|PENDING,RUNNING,WAITING\_APPROVAL,SUCCEEDED,FAILED|
|**auth\_result**|ALLOWED,DENIED|
|**index\_status**|PENDING,INDEXED,FAILED,TOMBSTONED|
|**knowledge\_source\_type**|MESSAGE,DOCUMENT|
|**embedding\_state**|PENDING,READY,FAILED,DELETED|
|**answer\_state**|ANSWERED,ABSTAINED,DENIED,FAILED|
|**rag\_issue\_type**|WRONG,OUTDATED,MISSING\_CITATION,UNAUTHORIZED|
|**index\_build\_state**|BUILDING,ACTIVE,RETIRED|
|**community\_topic\_source**|ADMIN,CLASSIFIER|
|**topic\_source**|ADMIN,CLASSIFIER|
|**recommendation\_surface**|HOME,SEARCH,SIDEBAR|
|**recall\_source**|POPULAR,CONTENT,COLLABORATIVE,EXPLORATION|
|**rec\_feedback**|INTERESTED,NOT\_INTERESTED,REPORT|
|**exclusion\_reason**|JOINED,HIDDEN,BLOCKED,REPORTED|
|**media\_mode**|BROADCAST,SCREEN\_SHARE|
|**media\_channel\_state**|ENABLED,DISABLED|
|**media\_session\_state**|SCHEDULED,STARTING,LIVE,ENDED,FAILED|
|**ingest\_protocol**|RTMP,SRT,WEBRTC|
|**stream\_grant\_type**|PUBLISH,PLAY|
|**node\_state**|HEALTHY,DRAINING,UNHEALTHY|
|**recording\_state**|DISABLED,PROCESSING,READY,DELETED|
|**notification\_scope**|GLOBAL,COMMUNITY,CHANNEL|
|**notification\_type**|MENTION,REPLY,INVITE,SYSTEM|
|**notification\_state**|PENDING,DELIVERED,READ,CANCELLED|
|**delivery\_transport**|IN\_APP,WEB\_PUSH,EMAIL|
|**delivery\_state**|PENDING,RETRYING,DELIVERED,FAILED|
|**webhook\_state**|ACTIVE,PAUSED,REVOKED|
|**execution\_state**|PENDING,RUNNING,COMPLETED,FAILED,CANCELLED|
|**privacy\_class**|PUBLIC,INTERNAL,RESTRICTED|
|**processing\_purpose**|OPERATIONS,RECOMMENDATION,SAFETY|
|**dedup\_status**|SEEN,EXPORTED|
|**export\_state**|PREPARING,COMMITTED,FAILED|
|**dataset\_state**|ACTIVE,DEPRECATED|
|**feature\_entity\_type**|USER,COMMUNITY,USER\_COMMUNITY|
|**feature\_data\_type**|FLOAT,INT,VECTOR,CATEGORICAL|
|**training\_job\_kind**|FEATURE\_BUILD,TRAIN,EVALUATE|
|**training\_job\_state**|QUEUED,RUNNING,SUCCEEDED,FAILED|
|**model\_task**|MODERATION,RECOMMENDATION,EMBEDDING|
|**model\_state**|ACTIVE,DEPRECATED|
|**model\_release\_state**|STAGING,CANARY,PRODUCTION,RETIRED|
|**eval\_kind**|PRECISION\_RECALL,NDCG,SAFETY,ACL|
|**consent\_type**|BEHAVIOR,AI,TRAINING|

Enum implementation guideline: stable closed states: PostgreSQL ENUM or VARCHAR+CHECK; frequently changing taxonomies/topics/feature keys use lookup tables, not enum migrations. DB ENUM ALTER under deployments needs expand/contract and backward compatibility. Enum lists are proposed requirements; review with product policy before hard-coding.
# **5. Indexing Masterclass — query-first, benchmark-led**
## **5.1 B-tree leftmost prefix và composite ordering**
Index (community\_id, status, created\_at DESC, id DESC) cho WHERE community\_id=? AND status=? ORDER BY created\_at DESC,id DESC LIMIT 30. Cột equality trước, sau đó sort/range; index (created\_at,community\_id) không thay thế tốt khi lọc community. Không thể máy móc theo quy tắc selectivity cao nhất: điều kiện equality + ORDER BY và correlation mới quyết định.
## **5.2 Keyset vs OFFSET**
SELECT ... WHERE channel\_id=$1 AND channel\_seq<$2 ORDER BY channel\_seq DESC LIMIT 50. Composite index (channel\_id,channel\_seq DESC) tránh quét bỏ 100K rows như OFFSET 100000; hỗ trợ stable cursor kể cả concurrent new writes. Đảo hướng >= theo after\_seq cần backfill và sort tăng.
## **5.3 INCLUDE / covering index**
INCLUDE(author\_user\_id,created\_at,status) cho lịch sử nếu query chỉ cần header có thể giảm heap fetch khi visibility map đủ all-visible. Không INCLUDE body\_text lớn vì index bloat, TOAST và WAL tăng. Key columns ảnh hưởng search/sort; INCLUDE chỉ payload; đo Index Only Scan qua EXPLAIN BUFFERS.
## **5.4 Partial index và active subsets**
CREATE INDEX ... ON subscriptions(subscriber\_id) WHERE status IN ('ACTIVE','TRIALING'). Nhỏ hơn full index khi subset ít; predicate query phải có dạng planner suy được. Prepared generic plan đôi khi không chứng minh status bound param; kiểm tra plan thực tế.
## **5.5 Unique + NULLS NOT DISTINCT**
Enforce semantic uniqueness; composite FK/UNIQUE columns có NULL thường cho phép nhiều row trùng null. PG 15+ NULLS NOT DISTINCT hoặc normalized sentinel/expression index tùy mô hình. Soft-delete reuse handle => UNIQUE(normalized\_handle) WHERE deleted\_at IS NULL.
## **5.6 HOT updates, fillfactor, WAL**
Mỗi index mới khiến INSERT/UPDATE/DELETE thêm I/O và WAL; update indexed status/version làm giảm HOT update; tách write-hot counters khỏi wide profile, giữ FILLFACTOR hợp lý, đánh giá pg\_stat\_user\_tables.n\_tup\_hot\_upd và pg\_stat\_wal. Index không miễn phí khi 3K writes/s.
## **5.7 Low cardinality / bitmap / BRIN**
Index boolean alone thường kém nếu TRUE nhiều; dùng partial index hoặc composite với tenant. BRIN trên append-only event\_time có correlation tốt, cực nhỏ; phù hợp analytics/events partitions, không thay B-tree lookup PK hay precise cursor.
## **5.8 Partitioning trade-off**
Messages partition theo hash(channel\_id) giúp localize writes/maintenance nhưng không tự động giải quyết one-channel hot row. Range(created\_at) giúp TTL drop partitions; global UNIQUE(channel,client\_id) khó enforce nếu partition key không nằm unique constraint. Dùng dedup registry độc lập, hoặc chọn partition key phù hợp uniqueness. Partition pruning kiểm tra EXPLAIN; quá nhiều partitions hại planning.
## **5.9 Tenant locality & row-level security**
community\_id đầu index cho tenant-scoped reads; security ở application access evaluator. RLS tùy threat model là defense-in-depth, nhưng DB connections dùng chung cần SET LOCAL tenant safely và tránh transaction pooling mismatch. Không coi WHERE tenant\_id=? do frontend truyền là auth.
## **5.10 Write hot row: channel\_sequences**
Atomic UPDATE ... RETURNING cấp seq trong transaction để commit order. Ở very hot channel row lock serialized; đo pg\_stat\_activity wait\_event, pg\_locks, pg\_stat\_statements. Nếu vượt budget: shard channel ownership/sequencer + fencing là ADR riêng; không tăng replicas giải quyết contention writer.
## **5.11 Visibility, deletes, indexes and search**
Soft delete làm index phình theo thời gian; tombstone cho correctness nhưng retention/compaction phải thực thi. ELK index state update dùng external version (content\_revision) và tombstone; RAG chunk invalidation; không trả kết quả chỉ dựa search hits trước ACL recheck.
## **5.12 Statistics, histogram and planner**
Autoanalyze thresholds, pg\_stat\_statements, extended statistics CREATE STATISTICS dependency/mcv trên (community\_id,status) khi correlated; tránh ép index bằng trực giác. Đo EXPLAIN (ANALYZE,BUFFERS,WAL) trên staging dataset representative, cache warm/cold.
## **5.13 Bloat and migration safety**
CREATE INDEX CONCURRENTLY tránh lock ghi lâu trên production (không trong transaction). Check invalid indexes, partition index strategy, pg\_repack/vacuum phù hợp, migration expand/contract và rollback; rollback index drop cũng có write and CPU costs.
## **5.14 Foreign-key indexing nuance**
PostgreSQL tạo index phía referenced PK/UNIQUE nhưng KHÔNG tự tạo index trên referencing FK. Index (message\_id) ở revisions/reactions dùng read JOIN và parent delete/constraint checks. Nhưng FK composite có thể reuse index existing prefix. Index theo workload thực tế, không tạo vô tội vạ.
## **5.15 Elasticsearch không phải relational DB**
Elasticsearch on-prem cho BM25 keyword, analyzers, vector kNN nếu license/version hỗ trợ; index per purpose, ILM, aliases, mappings, routing community scope khi hợp lý; no relational joins, read model async; Logstash cho log/event processing chứ không bắt buộc dùng cho DB CDC. Kibana quan sát và điều tra; tách cluster/index của sensitive messages khỏi operational logs ở mức ACL/retention.
## **5.16 Vector indexing trade-off**
HNSW/ANN đánh đổi tốc độ bộ nhớ và recall; dùng vector ANN chỉ sau khi ACL prefilter được thỏa mãn. Filter trước/giữa ANN có thể tụt recall với ít candidates; hybrid BM25 + dense search + reranking + final PostgreSQL/Access recheck, theo dõi recall@k và denied-count.
## **5.17 Connection pools, read replicas, consistency**
50K HTTP RPS read-heavy không phải 50K SQL queries/s; projection/cache/denormalize. Read replica lag và read-your-writes cho message ACK: critical read phải primary hoặc session watermark; PgBouncer/RDS proxy connection budget; replicas không scale writer.
## **5.18 Redis cache keys/invalidations**
ACL: acl:{community\_id}:{user\_id}:v{policy\_version}; list: channel:{id}:recent:rev{seq}; cache-aside TTL+jitter, negative caching bound, singleflight, stale-while-revalidate only public metadata; fail closed ACL on uncertainty, never cache private RAG outputs without scope/permission fingerprint.
## **5.19 PostgreSQL index catalog validation**
Use pg\_indexes, pg\_stat\_user\_indexes idx\_scan, pg\_stat\_statements mean/total execution, pgstattuple where warranted. Rarely scanned index may still be necessary for constraints; do not drop blindly. Mark indexes by read QPS, insert cost, index bytes and SLO contribution.
## **5.20 Index build rubric**
For every proposed index: Query ID, expected calls/sec, query text WHERE+ORDER+LIMIT, leading-column rationale, selectivity/cardinality, index bytes estimated, write amplification, explain plan, before/after p95/p99, regression tests. Prefer minimal indexes on write-heavy messaging tables.
# **6. Sample SQL / query contracts**
### **Message history**
CREATE INDEX CONCURRENTLY idx\_messages\_history ON messaging.messages (channel\_id, channel\_seq DESC) INCLUDE (id, author\_user\_id, created\_at, status);\
SELECT id,channel\_seq,author\_user\_id,body\_text,created\_at FROM messaging.messages WHERE channel\_id=$1 AND channel\_seq<$2 AND status='ACTIVE' ORDER BY channel\_seq DESC LIMIT $3;
### **Atomic seq allocation**
BEGIN;\
UPDATE messaging.channel\_sequences SET last\_seq=last\_seq+1 WHERE channel\_id=$1 RETURNING last\_seq;\
-- INSERT messages and outbox\_events in same transaction; then COMMIT.
### **Idempotency**
CREATE UNIQUE INDEX CONCURRENTLY uq\_msg\_dedup ON messaging.message\_idempotency\_keys (channel\_id,author\_user\_id,client\_message\_id);\
-- On retry compare request\_hash and return existing result. Keep registry if partitioned historical rows can expire.
### **Invite max uses**
UPDATE community.community\_invites SET used\_count=used\_count+1 WHERE id=$1 AND state='ACTIVE' AND expires\_at>now() AND (max\_uses IS NULL OR used\_count<max\_uses) RETURNING id;
### **Partial active moderation**
CREATE INDEX CONCURRENTLY idx\_cases\_open ON safety.moderation\_cases (community\_id,priority DESC,opened\_at,id) WHERE case\_state IN ('OPEN','INVESTIGATING');
### **Outbox polling**
CREATE INDEX CONCURRENTLY idx\_outbox\_due ON messaging.outbox\_events (next\_attempt\_at,created\_at) WHERE published\_at IS NULL;\
-- SELECT ... FOR UPDATE SKIP LOCKED with bounded leases; never SELECT all rows.
### **Analytics BRIN**
CREATE INDEX CONCURRENTLY idx\_events\_time\_brin ON analytics.behavior\_events USING BRIN(event\_time) WITH (pages\_per\_range=64);\
-- Evaluate correlation and partition pruning first.
### **Keyset multi-sort**
SELECT id,created\_at FROM community.communities WHERE visibility='PUBLIC' AND state='ACTIVE' AND (created\_at,id)<($1,$2) ORDER BY created\_at DESC,id DESC LIMIT 50;
### **RAG safe lookup**
-- 1 ELK candidate IDs with tenant/channel filter; 2 re-evaluate current ACL; 3 fetch authoritative revisions; 4 discard tombstones; 5 citations only to permitted sources.
# **7. Relationship map & database ownership rules**

|**Upstream**|**Downstream**|**Link**|**Correctness rule**|
| :- | :- | :- | :- |
|**Identity**|Community|user\_id logical, no FK|Ban/deletion propagation events; ACL authority Community|
|**Community**|Messaging|channel\_id/community\_id logical|Messaging cannot JOIN community tables; permission check API/policy snapshot|
|**Messaging**|Safety|message\_id,revision via events|MessageHidden tombstone and appeal feedback; no downstream writes to source|
|**Messaging**|Search/ELK|MessageCommitted/Edited/Tombstoned|revision guard; final ACL recheck|
|**Subscription**|Community/Media/Search|entitlement snapshot and policy\_version|Guard premium features; quota reservation durable|
|**Community**|Recommendation|CommunityPublished/PrivacyChanged|Never suggest private or excluded|
|**Identity**|Analytics|consent\_version / opted-out|Consent at collector, purge user features|
|**Analytics**|Recommendation|dataset version / model\_release|Training-serving parity; sample exposures|
|**Media**|Subscription|usage event idempotency|Meter actual media time, no media dependency on core chat|
|**Automation**|Messaging/Community|domain events read projections|Can react via allowed commands, not mutate foreign DB|
# **8. Access Patterns Master — workloads / index mapping**

Các ID trong bảng này có namespace `DB-AP-*` khi dẫn chiếu bên ngoài; bảng Architecture dùng `ARCH-AP-*`. Không coi cùng số là cùng use case. Xem [mapping theo nguồn](../database/design-review.md); giữ nguyên ID gốc trong các bảng.

|**ID**|**Request**|**Owner**|**Query shape**|**Index/design**|
| :- | :- | :- | :- | :- |
|**AP-01**|OIDC subject|identity:user\_profiles|issuer + subject|UNIQUE(oidc\_issuer,oidc\_subject)|
|**AP-02**|My active communities|community:memberships|user\_id,status JOIN communities via authorized service|INDEX(user\_id,status,joined\_at DESC)|
|**AP-03**|Channel tree|community:channels|community\_id,category,position|INDEX(community\_id,category\_id,position,id)|
|**AP-04**|Permission check|membership/role/override|community\_id,user\_id,principal\_ids|UNIQUE lookups; ACL policy\_version cache|
|**AP-05**|Channel history latest|messaging:messages|channel\_id,channel\_seq DESC LIMIT|INDEX(channel\_id,channel\_seq DESC)|
|**AP-06**|Backfill after cursor|messaging:messages|channel\_id,channel\_seq>cursor|Same B-tree backwards/forward scan|
|**AP-07**|Send message dedup|messaging:dedup|channel\_id,author\_id,client\_message\_id|UNIQUE triple|
|**AP-08**|Thread replies|messaging:messages|thread\_root\_message\_id,channel\_seq|Conditional INDEX(root,channel\_seq) if query costly|
|**AP-09**|Active subscription|subscription:subscriptions|subscriber,status|INDEX(subscriber\_type,subscriber\_id,status)|
|**AP-10**|Quota claim|subscription:usage\_periods|subscriber,feature,period\_start|UNIQUE composite + guarded row UPDATE|
|**AP-11**|Open reports|safety:cases|community,state,priority|partial active index|
|**AP-12**|Search channel history|ELK messages index|community\_id,channel\_id,ACL,query|keyword inverted index; content\_revision guard|
|**AP-13**|RAG evidence|knowledge\_chunks|source\_id,revision,ordinal|UNIQUE(source,ordinal,model\_ver)|
|**AP-14**|Rec candidates|discovery:profiles|public,recommendable,topic,language|candidate projection + Elastic retrieval|
|**AP-15**|Rec serving|recommendations:requests/impressions|user,request\_id|UNIQUE(request\_id); write batch async|
|**AP-16**|Training exports|analytics:behavior\_events|event\_time,consent,purpose|time partitions+BRIN+Parquet|
|**AP-17**|Due notifications|notification:deliveries|state,next\_attempt\_at|INDEX(state,next\_attempt\_at)|
|**AP-18**|Active media session|media:sessions|media\_channel\_id,live|partial unique live session|
|**AP-19**|Publisher token|media:grants|token\_jti\_hash,expiry|UNIQUE hash; revocation state|
|**AP-20**|Outbox relay|each owner outbox|pending and due|partial pending index|
# **9. Partitioning, retention, and volume plans**

|**Dataset**|**Initial tactic**|**Scale trigger / adaptation**|**Deletion / compliance**|
| :- | :- | :- | :- |
|**messages**|single table + index (channel,seq), size-monitor|partition after EXPLAIN/VACUUM pain; hash channel or range time with dedup plan|tombstone + retention jobs + search/embedding purge|
|**outbox/inbox**|small tables, aggressive archive|partition by time when >millions/day|purge after replay horizon|
|**behavior\_events**|append partitions per day/week + batch Parquet|local S3-compatible data lake, backfill from manifest|purpose-bound TTL, pseudonymization, consent purge|
|**message\_revisions**|append-only with restricted access|cold archive per retention|do not preserve deleted sensitive text forever|
|**ELK messages index**|versioned aliases and ILM|separate hot/warm shards if sustained load|delete/tombstone by source IDs|
|**ML feature snapshots**|versioned point-in-time, sparse pair|object Parquet for historical; serve recent only|purge user feature lineage|
|**AI audit**|redacted structured audit, short TTL|tier/aggregate billing metrics|separate legal audit retention|
# **10. ER-style cardinality outline**
## **01 Identity & User Profile**
- user\_profiles → user\_preferences/user\_topic\_interests 1:N
- user\_preferences → user\_profiles 1:1
- user\_topic\_interests → user\_profiles 1:N
- user\_blocks → user\_profiles 1:N
- user\_sessions\_audit → user\_profiles 1:N
- account\_deletion\_requests → user\_profiles 1:N
## **02 Community & Access**
- communities → categories/channels/memberships/roles 1:N
- community\_memberships → communities 1:N
- community\_roles → communities 1:N
- membership\_role\_grants → memberships N:M roles
- channel\_categories → communities 1:N
- channels → communities 1:N; categories 1:N
- channel\_permission\_overrides → channels 1:N
- community\_invites → communities 1:N
- invite\_redemptions → invites 1:N
- member\_ban\_records → communities 1:N
- ownership\_transfers → communities 1:N
- access\_policy\_audit → community 1:N
## **03 Messaging**
- channel\_sequences → One per channel
- messages → messages 1:N revisions/reactions/attachments/mentions
- message\_revisions → messages 1:N
- message\_idempotency\_keys → messages 1:1 logical
- threads → 1 root message : 0..1 thread
- message\_reactions → message N:M user reaction
- message\_reaction\_counts → message 1:N
- message\_mentions → messages 1:N
- message\_attachments → messages 1:N
- uploaded\_assets → assets 1:N links
- message\_pins → channel N:M messages
- read\_cursors → user N:M channels
- message\_retention\_jobs → channel logical 1:N
## **04 Subscription & Entitlement**
- plans → plans 1:N versions/subscriptions
- plan\_versions → plan 1:N
- plan\_entitlements → plan versions 1:N
- subscriptions → plan version 1:N
- subscription\_transitions → subscription 1:N
- entitlement\_snapshots → subscription logical 1:N
- usage\_periods → entitlement logical 1:N
- usage\_reservations → usage periods 1:N
- usage\_events → usage period 1:N logical
- invoices → invoice 1:N lines
- invoice\_lines → invoice 1:N
- payment\_simulator\_events → invoice 1:N
## **05 Trust & Safety / AI Moderation**
- community\_safety\_policies → policy history 1:N
- moderation\_reports → report -> case N:1
- moderation\_cases → cases 1:N reports/actions/classifications
- moderation\_case\_reports → cases N:M reports
- moderation\_classifications → message logical 1:N scores
- moderation\_actions → case 1:N
- moderation\_appeals → action 1:N
- spam\_rate\_counters → identity logical ref
- ai\_agent\_runs → case 1:N agent runs
- ai\_agent\_tool\_calls → run 1:N
## **06 Search & Knowledge / ELK / RAG**
- search\_projection\_ledger → logical source refs
- knowledge\_sources → source 1:N chunks
- knowledge\_chunks → source 1:N chunks
- rag\_query\_audit → audit 1:N citation refs
- rag\_answer\_citations → query 1:N
- rag\_feedback → query 1:N
- search\_index\_definitions → one alias : many index generations
## **07 Discovery & Recommendation**
- community\_discovery\_profiles → logical community 1:1
- community\_topics → topic N:M community
- community\_topic\_assignments → N:M
- user\_recommendation\_preferences → user logical 1:1
- user\_community\_exclusions → user logical 1:N
- recommendation\_requests → request 1:N exposures
- recommendation\_impressions → request 1:N
- recommendation\_feedback → identity logical ref
- candidate\_cache\_manifest → model logical ref
## **08 Media Control (OME)**
- media\_channels → channel logical 1:1
- media\_sessions → channel 1:N sessions
- media\_stream\_grants → session 1:N
- media\_nodes → node 1:N sessions
- media\_usage\_intervals → session 1:N
- media\_recording\_artifacts → session 1:N
## **09 Automation & Notification**
- notification\_preferences → user logical 1:N
- notifications → notification 1:N deliveries
- notification\_deliveries → notification 1:N
- webhook\_endpoints → community logical 1:N
- automation\_rules → rule 1:N executions
- automation\_executions → rule 1:N
- webhook\_deliveries → endpoint 1:N
## **10 Analytics & ML Data Products**
- collector\_event\_registry → registry 1:N logical events
- behavior\_events → raw event -> offline training
- collector\_dedup\_registry → one registry per event
- event\_export\_batches → events N:1 batch
- datasets → dataset 1:N versions
- dataset\_versions → dataset 1:N
- feature\_definitions → definition 1:N snapshots
- user\_feature\_snapshots → identity logical 1:N
- community\_feature\_snapshots → community logical 1:N
- user\_community\_feature\_snapshots → pair logical 1:N
- training\_jobs → dataset version 1:N
- model\_registry → registry 1:N releases
- model\_releases → model 1:N
- offline\_evaluations → release 1:N
- model\_prediction\_logs → release 1:N
- consent\_change\_events → identity logical 1:N
# **11. Database release gates & 50K RPS qualification**
- SQL correctness tests: concurrent invite last use, role escalation denied, idempotent SendMessage, revision order, expired quota reclaim, delete propagation, opt-out ML erasure.
- Physical schema validation: pg\_catalog checks foreign keys, unique constraints, index predicates, NOT NULL where state requires, nonnegative CHECK, stable migration rollback.
- Performance report per AP: dataset volume, QPS, p50/p95/p99, Explain Analyze Buffers/WAL, index size, cache hit, lock wait, deadlocks, I/O, WAL rate, vacuum lag.
- 50K read-heavy target requires caching/projections; load generator must not secretly hit only CDN static. Record SQL QPS and tenant distribution; define hot channel separately.
- Index acceptance: must improve measured SLO without disproportionate WAL and writes; remove redundant left-prefix indexes; ensure FK child indexes where cascade/check scans them.
- Privacy qualification: unauthorized ELK hits filtered, final ACL before RAG citations, deleted message disappears from user-facing results, revocation bounds measured and logged.
- Disaster recovery: backups + PITR verified on new DB; ELK projections rebuildable from canonical event history or snapshot + CDC; no assertion 99.99% until end-to-end tested.
- Model quality: unbiased exposure logging, temporal split, offline NDCG/precision/recall, online join/retention guards, A/B exposure denominator, cost and inference SLO, replay provenance.
# **12. Deviations / open decisions relative to source GLITCH docs**
- USER OVERRIDE: on-prem search stack is ELK (Elasticsearch + Logstash + Kibana). Source blueprint mentioned PostgreSQL FTS/pgvector first and optional Amazon OpenSearch at later AWS stage. This document overrides the on-prem search direction; PostgreSQL FTS may remain emergency fallback, not primary search plane.
- Entity catalogs, exact attribute lists, enum values, indices and data retention numbers are design proposals authored here; source docs define product features and ownership, not a complete approved physical DDL.
- Media: OvenMediaEngine supports one-to-many broadcast; multiparty interactive voice/camera may need a dedicated SFU in future ADR. No schema presumes OME can implement Discord multiparty semantics for free.
- Data localization, privacy consent age, legal hold, billing/tax provider, exact retention periods, plan quota numbers, model provider and feature flags require product/legal decisions before production.
- PostgreSQL partition scheme deliberately unresolved until representative data shape and hotspot benchmark; declaring partitioning prematurely would conceal uniqueness and operational trade-offs.

REFERENCE: [Architecture Word baseline](../GLITCH_01_System_Design_Architecture_Blueprint_VI.docx) và [Requirements Word baseline](../GLITCH_02_Features_FR_NFR_Specification_VI.docx), version 13 Oct 2026. PostgreSQL/Elasticsearch syntax cần kiểm chứng trên runtime đã pin trước migration. Bản Markdown này có amendments 2026-10-19; Word gốc giữ nguyên.
GLITCH  •  DATA ARCHITECTURE  |  DESIGN BASELINE v1.0  |  1

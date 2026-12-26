"""Authorization of the API use cases: negative cases first (wrong user,
missing permission, hidden resource is 404, AI consent off)."""

from __future__ import annotations

from dataclasses import dataclass

import pytest

from qa.adapters.postgres.store import NewSuggestion, VersionConflict
from qa.application.service import (
    AiDisabled,
    Forbidden,
    InvalidInput,
    InvalidState,
    NotFoundError,
    NotPublicSafe,
    QaService,
)
from tests.unit.fakes import (
    FakeBot,
    FakeCards,
    FakeCommunity,
    FakeLlm,
    FakeMessages,
    FakeRealtime,
    FakeStore,
    msg,
    uid,
)


@dataclass
class World:
    svc: QaService
    store: FakeStore
    messages: FakeMessages
    community: FakeCommunity
    bot: FakeBot
    cards: FakeCards
    community_id: str
    channel: str
    other_channel: str
    asker: str
    member: str
    admin: str
    outsider: str


def world() -> World:
    store, messages, bot, cards = FakeStore(), FakeMessages(), FakeBot(), FakeCards()
    community_id, channel, other = uid(), uid(), uid()
    asker, member, admin, outsider = uid(), uid(), uid(), uid()
    community = FakeCommunity(channel_community={channel: community_id, other: community_id})
    for u in (asker, member, admin):
        community.grant_read(u, channel)
    community.grant_read(admin, other)
    community.perms[(admin, channel)] = {"MANAGE_CHANNELS", "MANAGE_MESSAGES", "MANAGE_THREADS"}
    community.perms[(admin, other)] = {"MANAGE_MESSAGES"}
    community.community_perms[(admin, community_id)] = {"MANAGE_COMMUNITY", "MANAGE_MESSAGES"}
    svc = QaService(
        store=store,  # type: ignore[arg-type]
        community=community,
        messages=messages,
        bot=bot,
        realtime=FakeRealtime(),
        cards=cards,
        llm=FakeLlm(),
    )
    return World(
        svc, store, messages, community, bot, cards, community_id, channel, other, asker, member, admin, outsider
    )


async def suggestion(w: World, *, mode: str = "SUGGEST", evidence_channel: str | None = None) -> str:
    q = msg(w.channel, 3, "Làm sao để bật 2FA?", author=w.asker)
    w.messages.add(q)
    await w.store.insert_question(
        message_id=q.id,
        community_id=w.community_id,
        channel_id=w.channel,
        asker_id=w.asker,
        seq=3,
        mode=mode,
        score=0.9,
        delay_s=0,
    )
    sid = uid()
    await w.store.save_suggestion(
        NewSuggestion(
            id=sid,
            message_id=q.id,
            community_id=w.community_id,
            channel_id=w.channel,
            asker_id=w.asker,
            mode=mode,
            answer_md="Vào Cài đặt > Bảo mật [E1].",
            confidence=0.8,
            evidence=[{"ref": "E1", "message_id": uid(), "channel_id": evidence_channel or w.channel}],
            card_ids=[],
            provider="fake",
            model_id="fake",
            prompt_version="v1",
            input_tokens=1,
            output_tokens=1,
        )
    )
    return sid


async def test_config_requires_reading_and_manage_channels() -> None:
    w = world()
    with pytest.raises(NotFoundError):
        await w.svc.get_config(w.outsider, w.channel)
    with pytest.raises(Forbidden):
        await w.svc.get_config(w.member, w.channel)
    view = await w.svc.get_config(w.admin, w.channel)
    assert view.to_json()["mode"] == "OFF"


async def test_put_config_respects_ai_consent_and_version() -> None:
    w = world()
    w.messages.add(msg(w.channel, 41, "hello"))
    w.community.ai_enabled = False
    with pytest.raises(AiDisabled):
        await w.svc.put_config(w.admin, w.channel, mode="SUGGEST", min_confidence=0.7, public_delay_s=0, if_match=None)
    # Turning it OFF is always allowed.
    off = await w.svc.put_config(w.admin, w.channel, mode="OFF", min_confidence=0.7, public_delay_s=0, if_match=None)
    w.community.ai_enabled = True
    on = await w.svc.put_config(
        w.admin, w.channel, mode="PUBLIC_REPLY", min_confidence=0.8, public_delay_s=60, if_match=off.version
    )
    assert on.mode == "PUBLIC_REPLY" and w.store.cursor[w.channel] == 41  # history not scanned
    with pytest.raises(VersionConflict):
        await w.svc.put_config(w.admin, w.channel, mode="OFF", min_confidence=0.7, public_delay_s=0, if_match=1)
    with pytest.raises(Forbidden):
        await w.svc.put_config(w.member, w.channel, mode="OFF", min_confidence=0.7, public_delay_s=0, if_match=None)
    with pytest.raises(InvalidInput):
        await w.svc.put_config(w.admin, w.channel, mode="LOUD", min_confidence=0.7, public_delay_s=0, if_match=None)


async def test_private_suggestion_is_only_for_the_asker() -> None:
    w = world()
    sid = await suggestion(w)
    s = w.store.suggestions[sid]
    assert (await w.svc.suggestion_for_message(w.asker, s.message_id)).id == sid
    for other in (w.member, w.admin, w.outsider):
        with pytest.raises(NotFoundError):
            await w.svc.suggestion_for_message(other, s.message_id)
    with pytest.raises(NotFoundError):
        await w.svc.feedback(w.member, sid, "WRONG")
    # The asker lost access to the channel since: hidden.
    w.community.readable[w.asker][w.community_id] = set()
    with pytest.raises(NotFoundError):
        await w.svc.suggestion_for_message(w.asker, s.message_id)


async def test_public_reply_is_readable_and_private_cards_list_for_the_asker() -> None:
    w = world()
    sid = await suggestion(w)
    s = w.store.suggestions[sid]
    assert [x.id for x in await w.svc.private_suggestions(w.asker, w.channel)] == [sid]
    assert await w.svc.private_suggestions(w.member, w.channel) == []
    with pytest.raises(NotFoundError):
        await w.svc.private_suggestions(w.outsider, w.channel)
    await w.store.mark_published(sid, "0193aaaa-0000-7000-8000-0000000000b1", "PROMOTED")
    # Public now: other readers find it from the question, outsiders still do not.
    assert (await w.svc.suggestion_for_message(w.member, s.message_id)).id == sid
    with pytest.raises(NotFoundError):
        await w.svc.suggestion_for_message(w.outsider, s.message_id)
    assert await w.svc.private_suggestions(w.asker, w.channel) == []


async def test_promote_rechecks_public_scope() -> None:
    w = world()
    w.store.set_config(w.channel, w.community_id, "SUGGEST")
    unsafe = await suggestion(w, evidence_channel=w.other_channel)
    with pytest.raises(NotPublicSafe):
        await w.svc.promote(w.asker, unsafe)
    assert w.bot.posts == {}


async def test_promote_allows_sources_every_member_reads() -> None:
    w = world()
    w.store.set_config(w.channel, w.community_id, "SUGGEST")
    w.community.shared = {w.other_channel}
    sid = await suggestion(w, evidence_channel=w.other_channel)
    assert (await w.svc.promote(w.asker, sid)).state == "PROMOTED"
    assert len(w.bot.posts) == 1


async def test_promote_by_asker_posts_once_and_others_cannot() -> None:
    w = world()
    w.store.set_config(w.channel, w.community_id, "SUGGEST")
    sid = await suggestion(w)
    with pytest.raises(NotFoundError):
        await w.svc.promote(w.member, sid)
    s1 = await w.svc.promote(w.asker, sid)
    s2 = await w.svc.promote(w.asker, sid)
    assert s1.state == "PROMOTED" and s1.bot_message_id == s2.bot_message_id and len(w.bot.posts) == 1
    # Once public, members can give feedback; three negatives send cards to review.
    await w.svc.feedback(w.member, sid, "NOT_HELPFUL")


async def test_retract_by_asker_or_message_manager() -> None:
    w = world()
    w.store.set_config(w.channel, w.community_id, "SUGGEST")
    sid = await suggestion(w)
    await w.svc.promote(w.asker, sid)
    with pytest.raises(Forbidden):
        await w.svc.retract(w.member, sid)
    with pytest.raises(NotFoundError):
        await w.svc.retract(w.outsider, sid)
    s = await w.svc.retract(w.admin, sid)
    assert s.state == "RETRACTED" and w.bot.retracted == [s.bot_message_id]
    with pytest.raises(InvalidState):
        await w.svc.promote(w.asker, sid)


async def test_negative_feedback_sends_cards_to_review() -> None:
    w = world()
    w.store.set_config(w.channel, w.community_id, "PUBLIC_REPLY")
    card = w.store.add_card(w.community_id, w.channel, sources=[uid()])
    sid = await suggestion(w, mode="PUBLIC_REPLY")
    s = w.store.suggestions[sid]
    from dataclasses import replace

    w.store.suggestions[sid] = replace(s, card_ids=[card.id], bot_message_id=uid())
    voters = [w.asker, w.member, w.admin]
    for v in voters:
        await w.svc.feedback(v, sid, "WRONG")
    assert w.store.cards[card.id].status == "NEEDS_REVIEW"


async def test_resolve_needs_asker_or_manage_threads() -> None:
    w = world()
    q = msg(w.channel, 1, "Làm sao để bật 2FA?", author=w.asker)
    a = msg(w.channel, 2, "Vào Bảo mật", reply_to=q.id)
    elsewhere = msg(w.other_channel, 1, "khác channel")
    w.messages.add(q, a, elsewhere)
    with pytest.raises(Forbidden):
        await w.svc.resolve(w.member, q.id, [a.id])
    with pytest.raises(NotFoundError):
        await w.svc.resolve(w.outsider, q.id, [])
    with pytest.raises(InvalidInput):
        await w.svc.resolve(w.asker, q.id, [elsewhere.id])
    assert await w.svc.resolve(w.asker, q.id, [a.id]) is True
    assert await w.svc.resolve(w.admin, q.id, []) is False  # already queued
    w.community.ai_enabled = False
    q2 = msg(w.channel, 3, "Câu khác?", author=w.asker)
    w.messages.add(q2)
    with pytest.raises(AiDisabled):
        await w.svc.resolve(w.asker, q2.id, [])


async def test_library_filters_by_readable_channels_and_drafts_need_permission() -> None:
    w = world()
    visible = w.store.add_card(w.community_id, w.channel, sources=[uid()])
    w.store.add_card(w.community_id, w.other_channel, sources=[uid()])
    w.store.add_card(w.community_id, w.channel, status="DRAFT", sources=[uid()])
    page = await w.svc.list_cards(w.member, w.community_id, status=None, query=None, cursor=None, limit=20)
    assert [c.id for c in page.items] == [visible.id]
    with pytest.raises(Forbidden):
        await w.svc.list_cards(w.member, w.community_id, status="DRAFT", query=None, cursor=None, limit=20)
    drafts = await w.svc.list_cards(w.admin, w.community_id, status="DRAFT", query=None, cursor=None, limit=20)
    assert len(drafts.items) == 1
    with pytest.raises(NotFoundError):
        await w.svc.list_cards(w.outsider, w.community_id, status=None, query=None, cursor=None, limit=20)
    with pytest.raises(InvalidInput):
        await w.svc.list_cards(w.member, w.community_id, status=None, query=None, cursor="%%%", limit=20)


async def test_patch_card_needs_manage_messages_and_current_version() -> None:
    w = world()
    card = w.store.add_card(w.community_id, w.other_channel, sources=[uid()])
    with pytest.raises(NotFoundError):  # member cannot read the card's channel
        await w.svc.patch_card(w.member, card.id, if_match=1, title="x", answer_md=None, tags=None, status=None)
    mine = w.store.add_card(w.community_id, w.channel, sources=[uid()])
    with pytest.raises(Forbidden):
        await w.svc.patch_card(w.member, mine.id, if_match=1, title="x", answer_md=None, tags=None, status=None)
    out = await w.svc.patch_card(
        w.admin, mine.id, if_match=1, title="Bật 2FA", answer_md=None, tags=None, status="ARCHIVED"
    )
    assert out.status == "ARCHIVED" and out.version == 2
    assert w.cards.docs[mine.id]["status"] == "ARCHIVED"
    with pytest.raises(VersionConflict):
        await w.svc.patch_card(w.admin, mine.id, if_match=1, title=None, answer_md=None, tags=None, status="PUBLISHED")
    with pytest.raises(InvalidInput):
        await w.svc.patch_card(w.admin, mine.id, if_match=2, title=None, answer_md=None, tags=None, status="STALE")


async def test_stats_need_manage_community() -> None:
    w = world()
    with pytest.raises(NotFoundError):
        await w.svc.stats(w.outsider, w.community_id, None, None)
    with pytest.raises(Forbidden):
        await w.svc.stats(w.member, w.community_id, None, None)

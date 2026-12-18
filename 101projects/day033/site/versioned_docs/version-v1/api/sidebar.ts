import type { SidebarsConfig } from "@docusaurus/plugin-content-docs";

const sidebar: SidebarsConfig = {
  apisidebar: [
    {
      type: "doc",
      id: "api/sns-api",
    },
    {
      type: "category",
      label: "users",
      items: [
        {
          type: "doc",
          id: "api/get-me",
          label: "ログインしている自分",
          className: "menu__list-item--deprecated api-method get",
        },
        {
          type: "doc",
          id: "api/update-me",
          label: "自分のプロフィールを直す",
          className: "menu__list-item--deprecated api-method patch",
        },
        {
          type: "doc",
          id: "api/list-follow-requests",
          label: "自分への承認待ちのフォロー",
          className: "menu__list-item--deprecated api-method get",
        },
        {
          type: "doc",
          id: "api/approve-follow-request",
          label: "フォローを承認する",
          className: "menu__list-item--deprecated api-method post",
        },
        {
          type: "doc",
          id: "api/reject-follow-request",
          label: "フォローを断る",
          className: "menu__list-item--deprecated api-method delete",
        },
        {
          type: "doc",
          id: "api/get-profile",
          label: "プロフィール（鍵アカウントでも、プロフィールと数は誰でも見える）",
          className: "menu__list-item--deprecated api-method get",
        },
        {
          type: "doc",
          id: "api/follow",
          label: "フォローする（鍵アカウントなら承認待ちになる。もうしていれば今の状態を返す）",
          className: "menu__list-item--deprecated api-method put",
        },
        {
          type: "doc",
          id: "api/unfollow",
          label: "フォローをやめる（承認待ちの取り下げも）",
          className: "menu__list-item--deprecated api-method delete",
        },
      ],
    },
    {
      type: "category",
      label: "posts",
      items: [
        {
          type: "doc",
          id: "api/list-user-posts",
          label: "その人の投稿（新しい順）",
          className: "menu__list-item--deprecated api-method get",
        },
        {
          type: "doc",
          id: "api/create-post",
          label: "投稿する",
          className: "menu__list-item--deprecated api-method post",
        },
        {
          type: "doc",
          id: "api/get-post",
          label: "投稿を1つ（見えない投稿は 404。あることも教えない）",
          className: "menu__list-item--deprecated api-method get",
        },
        {
          type: "doc",
          id: "api/delete-post",
          label: "自分の投稿を消す",
          className: "menu__list-item--deprecated api-method delete",
        },
        {
          type: "doc",
          id: "api/like-post",
          label: "いいねする（何回呼んでも1つ）",
          className: "menu__list-item--deprecated api-method put",
        },
        {
          type: "doc",
          id: "api/unlike-post",
          label: "いいねを取り消す",
          className: "menu__list-item--deprecated api-method delete",
        },
        {
          type: "doc",
          id: "api/get-timeline",
          label: "自分とフォロー（承認済み）している人の投稿（新しい順）",
          className: "menu__list-item--deprecated api-method get",
        },
      ],
    },
  ],
};

export default sidebar.apisidebar;

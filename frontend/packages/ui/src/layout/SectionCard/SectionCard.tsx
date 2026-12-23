import type { ReactNode } from "react";
import { Tile } from "@carbon/react";

import "./section-card.scss";

type SectionCardProps = {
  title?: string;
  description?: string;
  icon?: React.ElementType;
  actions?: ReactNode;
  children: ReactNode;
  className?: string;
};

export function SectionCard({
  title,
  description,
  icon: Icon,
  actions,
  children,
  className = "",
}: SectionCardProps) {
  return (
    <Tile className={`moh-card moh-section-card ${className}`.trim()}>
      {(title || description || actions) && (
        <div className="moh-card__header">
          <div className="moh-card__title-wrap">
            {Icon && (
              <span className="moh-card__icon" aria-hidden="true">
                <Icon size={18} />
              </span>
            )}

            <div>
              {title && <h3 className="moh-card__title">{title}</h3>}
              {description && <p className="moh-card__description">{description}</p>}
            </div>
          </div>

          {actions && <div className="moh-card__actions">{actions}</div>}
        </div>
      )}

      <div className="moh-card__body">{children}</div>
    </Tile>
  );
}
